package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/gaucho-racing/mapache/pkg/jobs"
)

type vehicleKey struct{ orgID, vehicleID string }

// Touches collects the span of readings each vehicle received and asks for
// its sessions to be detected again over it, once per interval rather than
// once per upload.
type Touches struct {
	enqueue func(ctx context.Context, p jobs.InferSessionsPayload) error

	mu    sync.Mutex
	spans map[vehicleKey][2]int64
}

func NewTouches(enqueue func(ctx context.Context, p jobs.InferSessionsPayload) error) *Touches {
	return &Touches{enqueue: enqueue, spans: map[vehicleKey][2]int64{}}
}

// touches is set when ingest can enqueue jobs; without it nothing is
// recorded.
var touches *Touches

func SetTouches(t *Touches) { touches = t }

func (t *Touches) record(parts []Part) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range parts {
		if p.Batch.Len() == 0 {
			continue
		}
		lo, hi := p.Batch.ts[0], p.Batch.ts[0]
		for _, ts := range p.Batch.ts {
			lo, hi = min(lo, ts), max(hi, ts)
		}
		k := vehicleKey{p.Uploader.OrgID, p.Uploader.VehicleID}
		if s, ok := t.spans[k]; ok {
			lo, hi = min(lo, s[0]), max(hi, s[1])
		}
		t.spans[k] = [2]int64{lo, hi}
	}
}

// Run flushes every interval until ctx is done. A span that fails to
// enqueue is kept for the next flush.
func (t *Touches) Run(ctx context.Context, interval time.Duration) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			t.Flush(ctx)
		}
	}
}

// Flush enqueues everything recorded so far. Shutdown calls it once the
// consumers have drained.
func (t *Touches) Flush(ctx context.Context) {
	t.mu.Lock()
	spans := t.spans
	t.spans = map[vehicleKey][2]int64{}
	t.mu.Unlock()
	for k, s := range spans {
		from, to := time.UnixMicro(s[0]).UTC(), time.UnixMicro(s[1]+1).UTC()
		p := jobs.InferSessionsPayload{OrgID: k.orgID, VehicleID: k.vehicleID, From: &from, To: &to}
		if err := t.enqueue(ctx, p); err != nil {
			slog.Warn("enqueue session inference", "vehicle_id", k.vehicleID, "error", err)
			t.record([]Part{{Uploader: &Uploader{OrgID: k.orgID, VehicleID: k.vehicleID}, Batch: &Batch{ts: []int64{s[0], s[1]}}}})
		}
	}
}
