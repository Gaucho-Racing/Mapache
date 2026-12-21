package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"math"
	"strconv"
	"time"

	"github.com/gaucho-racing/mapache/pkg/ratelimit"
	"github.com/valkey-io/valkey-go"
)

// LimitError carries how long the client should wait before retrying.
type LimitError struct {
	Message    string
	RetryAfter time.Duration
	// Busy means this instance is at capacity rather than a limit being reached.
	Busy bool
}

func (e *LimitError) Error() string { return e.Message }

func (e *LimitError) RetryAfterSeconds() int {
	return int(math.Ceil(e.RetryAfter.Seconds()))
}

var ErrSignalsOverBurst = errors.New("this upload has more signals than its rate limit allows at once; split it into smaller uploads")

// takeTokens charges ARGV[1] tokens to every bucket in KEYS, or to none of
// them. Each bucket's rate per minute and burst follow as ARGV pairs. It uses
// the server's clock, so replicas with skewed clocks agree.
var takeTokens = valkey.NewLuaScript(`
local t = redis.call('TIME')
local now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
local cost = tonumber(ARGV[1])
local tokens = {}
local wait = 0
for i = 1, #KEYS do
  local rate = tonumber(ARGV[2 * i]) / 60000
  local burst = tonumber(ARGV[2 * i + 1])
  local state = redis.call('HMGET', KEYS[i], 'tokens', 'ts')
  local level = tonumber(state[1]) or burst
  local ts = tonumber(state[2]) or now
  level = math.min(burst, level + math.max(0, now - ts) * rate)
  tokens[i] = level
  if level < cost then
    wait = math.max(wait, math.ceil((cost - level) / rate))
  end
end
if wait > 0 then
  return {0, wait}
end
for i = 1, #KEYS do
  local rate = tonumber(ARGV[2 * i]) / 60000
  local burst = tonumber(ARGV[2 * i + 1])
  redis.call('HSET', KEYS[i], 'tokens', tostring(tokens[i] - cost), 'ts', now)
  redis.call('PEXPIRE', KEYS[i], math.ceil(burst / rate) + 60000)
end
return {1, 0}
`)

// acquireSlot adds ARGV[2] to the set of uploads in progress in KEYS[1] if
// fewer than ARGV[1] are, dropping entries older than ARGV[3] milliseconds.
var acquireSlot = valkey.NewLuaScript(`
local t = redis.call('TIME')
local now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
local stale = tonumber(ARGV[3])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - stale)
if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[1]) then
  return 0
end
redis.call('ZADD', KEYS[1], now, ARGV[2])
redis.call('PEXPIRE', KEYS[1], stale)
return 1
`)

// Limiter enforces the registry's limits in Valkey, so every ingest replica
// shares them. If Valkey is unreachable it lets uploads through: losing
// limits briefly is better than refusing telemetry, and the per-instance
// cap still bounds memory.
type Limiter struct {
	client valkey.Client
	global chan struct{}
}

func NewLimiter(client valkey.Client, maxConcurrentUploads int) *Limiter {
	return &Limiter{client: client, global: make(chan struct{}, maxConcurrentUploads)}
}

func bucketKey(up *Uploader, limit string) string {
	l, _ := ratelimit.Lookup(limit)
	return ratelimit.StateKey(l, up.OrgID, up.KeyID)
}

// Begin admits one upload before its body is read. The returned release must
// be called once the upload finishes.
func (l *Limiter) Begin(ctx context.Context, up *Uploader) (release func(), err error) {
	select {
	case l.global <- struct{}{}:
	default:
		return nil, &LimitError{Message: "ingest is at capacity; retry shortly", RetryAfter: 5 * time.Second, Busy: true}
	}
	releaseGlobal := func() { <-l.global }

	slotKey := bucketKey(up, ratelimit.IngestHTTPKeyConcurrentUploads)
	slot := randomID()
	acquired, err := acquireSlot.Exec(ctx, l.client, []string{slotKey}, []string{
		strconv.FormatInt(up.Limits[ratelimit.IngestHTTPKeyConcurrentUploads].Burst, 10), slot, strconv.FormatInt(ratelimit.StaleSlot.Milliseconds(), 10),
	}).AsInt64()
	if err != nil {
		slog.Warn("rate limiter unavailable, admitting upload", "error", err)
		return releaseGlobal, nil
	}
	if acquired == 0 {
		releaseGlobal()
		return nil, &LimitError{Message: "too many uploads in progress for this key", RetryAfter: 5 * time.Second}
	}
	releaseSlot := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := l.client.Do(ctx, l.client.B().Zrem().Key(slotKey).Member(slot).Build()).Error(); err != nil {
			slog.Warn("release upload slot", "error", err)
		}
		releaseGlobal()
	}

	if err := l.take(ctx, up, 1, "too many upload requests for this key", ratelimit.IngestHTTPKeyRequestCount); err != nil {
		releaseSlot()
		return nil, err
	}
	return releaseSlot, nil
}

// TakeSignals charges n signals to the key and its organization, or takes
// nothing and says how long until they would fit.
func (l *Limiter) TakeSignals(ctx context.Context, up *Uploader, n int) error {
	if n == 0 {
		return nil
	}
	return l.take(ctx, up, int64(n), "too many signals uploaded", ratelimit.IngestHTTPKeySignalCount, ratelimit.IngestHTTPOrgSignalCount)
}

// TakeMessage charges one MQTT message carrying n signals. Unlike HTTP there
// is no way to ask the publisher to retry, so a refused message is dropped.
func (l *Limiter) TakeMessage(ctx context.Context, up *Uploader, n int) error {
	if err := l.take(ctx, up, 1, "too many messages published for this key", ratelimit.IngestMQTTKeyMessageCount); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	return l.take(ctx, up, int64(n), "too many signals published", ratelimit.IngestMQTTKeySignalCount, ratelimit.IngestMQTTOrgSignalCount)
}

func (l *Limiter) take(ctx context.Context, up *Uploader, cost int64, message string, limits ...string) error {
	keys := make([]string, len(limits))
	args := []string{strconv.FormatInt(cost, 10)}
	for i, limit := range limits {
		v := up.Limits[limit]
		if cost > v.Burst {
			return ErrSignalsOverBurst
		}
		keys[i] = bucketKey(up, limit)
		args = append(args, strconv.FormatInt(v.PerMinute, 10), strconv.FormatInt(v.Burst, 10))
	}
	reply, err := takeTokens.Exec(ctx, l.client, keys, args).AsIntSlice()
	if err != nil {
		slog.Warn("rate limiter unavailable, admitting upload", "error", err)
		return nil
	}
	if reply[0] == 0 {
		return &LimitError{Message: message, RetryAfter: time.Duration(reply[1]) * time.Millisecond}
	}
	return nil
}

func randomID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
