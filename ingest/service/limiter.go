package service

import (
	"errors"
	"math"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// LimitError carries how long the client should wait before retrying.
type LimitError struct {
	Message    string
	RetryAfter time.Duration
	// Busy means the whole service is at capacity rather than this key over its limit.
	Busy bool
}

func (e *LimitError) Error() string { return e.Message }

var ErrTooManyReadings = errors.New("this upload has more readings than one key may send at once; split it into smaller uploads")

type LimiterConfig struct {
	RequestsPerMinute       int
	RequestBurst            int
	ReadingsPerMinute       int
	ReadingsBurst           int
	ConcurrentUploadsPerKey int
	MaxConcurrentUploads    int
}

// Limiter keeps every limit in memory, so each ingest replica enforces them
// on its own; with several replicas a key gets up to that many times its limit.
type Limiter struct {
	cfg    LimiterConfig
	global chan struct{}

	mu   sync.Mutex
	keys map[string]*keyLimits
}

type keyLimits struct {
	requests *rate.Limiter
	readings *rate.Limiter
	inFlight int
	lastSeen time.Time
}

func NewLimiter(cfg LimiterConfig) *Limiter {
	l := &Limiter{cfg: cfg, global: make(chan struct{}, cfg.MaxConcurrentUploads), keys: map[string]*keyLimits{}}
	go l.evictIdle()
	return l
}

func perMinute(n int) rate.Limit {
	return rate.Limit(float64(n) / 60)
}

func (l *Limiter) key(keyID string) *keyLimits {
	k, ok := l.keys[keyID]
	if !ok {
		k = &keyLimits{
			requests: rate.NewLimiter(perMinute(l.cfg.RequestsPerMinute), l.cfg.RequestBurst),
			readings: rate.NewLimiter(perMinute(l.cfg.ReadingsPerMinute), l.cfg.ReadingsBurst),
		}
		l.keys[keyID] = k
	}
	k.lastSeen = time.Now()
	return k
}

// Begin admits one upload for keyID before its body is read. The returned
// release must be called once the upload finishes.
func (l *Limiter) Begin(keyID string) (release func(), err error) {
	select {
	case l.global <- struct{}{}:
	default:
		return nil, &LimitError{Message: "ingest is at capacity; retry shortly", RetryAfter: 5 * time.Second, Busy: true}
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	k := l.key(keyID)
	if k.inFlight >= l.cfg.ConcurrentUploadsPerKey {
		<-l.global
		return nil, &LimitError{Message: "too many uploads in progress for this key", RetryAfter: 5 * time.Second}
	}
	r := k.requests.Reserve()
	if delay := r.Delay(); delay > 0 {
		r.Cancel()
		<-l.global
		return nil, &LimitError{Message: "too many uploads for this key", RetryAfter: delay}
	}
	k.inFlight++
	return func() {
		l.mu.Lock()
		k.inFlight--
		l.mu.Unlock()
		<-l.global
	}, nil
}

// TakeReadings charges n readings to keyID, or takes nothing and says how
// long until they would fit.
func (l *Limiter) TakeReadings(keyID string, n int) error {
	if n == 0 {
		return nil
	}
	if n > l.cfg.ReadingsBurst {
		return ErrTooManyReadings
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	r := l.key(keyID).readings.ReserveN(time.Now(), n)
	if delay := r.Delay(); delay > 0 {
		r.Cancel()
		return &LimitError{Message: "too many readings uploaded for this key", RetryAfter: delay}
	}
	return nil
}

func (e *LimitError) RetryAfterSeconds() int {
	return int(math.Ceil(e.RetryAfter.Seconds()))
}

func (l *Limiter) evictIdle() {
	for range time.Tick(time.Minute) {
		l.mu.Lock()
		for id, k := range l.keys {
			if k.inFlight == 0 && time.Since(k.lastSeen) > 10*time.Minute {
				delete(l.keys, id)
			}
		}
		l.mu.Unlock()
	}
}
