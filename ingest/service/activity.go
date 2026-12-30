package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

const (
	TransportHTTP  = "http"
	TransportMQTT  = "mqtt"
	TransportKafka = "kafka"
)

const (
	ProblemInvalidSignals = "invalid_signals"
	ProblemInvalidFrames  = "invalid_frames"
	ProblemMalformed      = "malformed"
	ProblemTooLarge       = "too_large"
	ProblemRateLimited    = "rate_limited"
	ProblemCredential     = "credential"
	ProblemUnavailable    = "unavailable"
)

// Event is one upload, message or record from a known key, as the ingest
// page shows it. Refused means nothing in it was stored.
type Event struct {
	Uploader  *Uploader
	Transport string
	Bytes     int
	Accepted  int
	Rejected  int
	Refused   bool
	Problem   *Problem
}

type Problem struct {
	Kind     string
	Message  string
	UploadID string
	Errors   []RowError
}

type RecorderLimits struct {
	FlushInterval     time.Duration
	ProblemsPerMinute int
	MaxProblems       int
	ErrorsPerProblem  int
}

type activityKey struct {
	org, vehicle, device, transport string
	minute                          int64
}

type activityRow struct {
	messages, flagged, refused, accepted, rejected, bytes uint64
	last                                                  time.Time
}

type problemRow struct {
	org, vehicle, device, key, transport string
	at                                   time.Time
	accepted, rejected                   int
	Problem
}

type sampleKey struct {
	key    string
	minute int64
}

// Recorder counts ingest activity per stream and minute in memory and writes
// it to ClickHouse every flush interval, with a sample of problems capped per
// key and minute so a misbehaving device cannot flood the table. It is
// best-effort: a crash loses at most one interval.
type Recorder struct {
	conn   driver.Conn
	limits RecorderLimits

	mu       sync.Mutex
	activity map[activityKey]*activityRow
	problems []problemRow
	sampled  map[sampleKey]int

	stop    context.CancelFunc
	stopped chan struct{}
}

func StartRecorder(conn driver.Conn, limits RecorderLimits) *Recorder {
	ctx, stop := context.WithCancel(context.Background())
	r := &Recorder{
		conn:     conn,
		limits:   limits,
		activity: map[activityKey]*activityRow{},
		sampled:  map[sampleKey]int{},
		stop:     stop,
		stopped:  make(chan struct{}),
	}
	go r.run(ctx)
	return r
}

func (r *Recorder) Record(ev Event) {
	up := ev.Uploader
	if up == nil {
		return
	}
	now := time.Now().UTC()
	minute := now.Truncate(time.Minute).Unix()

	r.mu.Lock()
	defer r.mu.Unlock()
	key := activityKey{org: up.OrgID, vehicle: up.VehicleID, device: up.DeviceID, transport: ev.Transport, minute: minute}
	row := r.activity[key]
	if row == nil {
		row = &activityRow{}
		r.activity[key] = row
	}
	row.messages++
	row.accepted += uint64(ev.Accepted)
	row.rejected += uint64(ev.Rejected)
	row.bytes += uint64(ev.Bytes)
	row.last = now
	if ev.Refused {
		row.refused++
	}
	if ev.Problem == nil {
		return
	}
	row.flagged++

	sample := sampleKey{key: up.KeyID, minute: minute}
	if r.sampled[sample] >= r.limits.ProblemsPerMinute || len(r.problems) >= r.limits.MaxProblems {
		return
	}
	r.sampled[sample]++
	p := *ev.Problem
	if len(p.Errors) > r.limits.ErrorsPerProblem {
		p.Errors = p.Errors[:r.limits.ErrorsPerProblem]
	}
	r.problems = append(r.problems, problemRow{
		org: up.OrgID, vehicle: up.VehicleID, device: up.DeviceID, key: up.KeyID, transport: ev.Transport,
		at: now, accepted: ev.Accepted, rejected: ev.Rejected, Problem: p,
	})
}

func (r *Recorder) Shutdown(ctx context.Context) {
	r.stop()
	select {
	case <-r.stopped:
	case <-ctx.Done():
	}
}

func (r *Recorder) run(ctx context.Context) {
	defer close(r.stopped)
	ticker := time.NewTicker(r.limits.FlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			final, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			r.flush(final)
			cancel()
			return
		case <-ticker.C:
			r.flush(ctx)
		}
	}
}

func (r *Recorder) flush(ctx context.Context) {
	r.mu.Lock()
	activity, problems := r.activity, r.problems
	r.activity, r.problems = map[activityKey]*activityRow{}, nil
	current := time.Now().UTC().Truncate(time.Minute).Unix()
	for k := range r.sampled {
		if k.minute < current {
			delete(r.sampled, k)
		}
	}
	r.mu.Unlock()

	if len(activity) > 0 {
		if err := r.insertActivity(ctx, activity); err != nil {
			slog.Warn("record ingest activity, keeping it for the next flush", "streams", len(activity), "error", err)
			r.restore(activity)
		}
	}
	if len(problems) > 0 {
		if err := r.insertProblems(ctx, problems); err != nil {
			slog.Warn("record ingest problems, dropping them", "problems", len(problems), "error", err)
		}
	}
}

// restore merges counts that failed to write back in, so a ClickHouse outage
// delays activity rather than losing it. Rows are per minute, so this stays
// bounded by streams times minutes of outage.
func (r *Recorder) restore(activity map[activityKey]*activityRow) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, old := range activity {
		row := r.activity[k]
		if row == nil {
			r.activity[k] = old
			continue
		}
		row.messages += old.messages
		row.flagged += old.flagged
		row.refused += old.refused
		row.accepted += old.accepted
		row.rejected += old.rejected
		row.bytes += old.bytes
		if old.last.After(row.last) {
			row.last = old.last
		}
	}
}

func (r *Recorder) insertActivity(ctx context.Context, activity map[activityKey]*activityRow) error {
	batch, err := r.conn.PrepareBatch(ctx,
		"INSERT INTO ingest_activity (org_id, vehicle_id, device_id, transport, minute, messages, flagged, refused, accepted, rejected, bytes, last_at)")
	if err != nil {
		return fmt.Errorf("prepare activity insert: %w", err)
	}
	for k, row := range activity {
		if err := batch.Append(k.org, k.vehicle, k.device, k.transport, time.Unix(k.minute, 0).UTC(),
			row.messages, row.flagged, row.refused, row.accepted, row.rejected, row.bytes, row.last); err != nil {
			_ = batch.Abort()
			return fmt.Errorf("append activity: %w", err)
		}
	}
	return batch.Send()
}

func (r *Recorder) insertProblems(ctx context.Context, problems []problemRow) error {
	batch, err := r.conn.PrepareBatch(ctx,
		"INSERT INTO ingest_problem (org_id, vehicle_id, device_id, key_id, transport, at, kind, message, upload_id, accepted, rejected, errors)")
	if err != nil {
		return fmt.Errorf("prepare problem insert: %w", err)
	}
	for _, p := range problems {
		errs := p.Errors
		if errs == nil {
			errs = []RowError{}
		}
		encoded, err := json.Marshal(errs)
		if err != nil {
			_ = batch.Abort()
			return fmt.Errorf("encode problem errors: %w", err)
		}
		if err := batch.Append(p.org, p.vehicle, p.device, p.key, p.transport, p.at, p.Kind, p.Message, p.UploadID,
			uint32(p.accepted), uint32(p.rejected), string(encoded)); err != nil {
			_ = batch.Abort()
			return fmt.Errorf("append problem: %w", err)
		}
	}
	return batch.Send()
}
