package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/gaucho-racing/mapache/pkg/jobs/queue"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/signal"
	"github.com/gaucho-racing/mapache/sessions/config"
	"gorm.io/gorm"
)

// MergeInfer runs a burst of inference jobs for one vehicle as one, over the
// union of their ranges.
func MergeInfer(into, next json.RawMessage) (json.RawMessage, error) {
	var a, b jobs.InferSessionsPayload
	if err := json.Unmarshal(into, &a); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(next, &b); err != nil {
		return nil, err
	}
	a.Full = a.Full || b.Full
	if a.Full {
		a.From, a.To = nil, nil
	} else {
		a.From = earliest(a.From, b.From)
		a.To = latest(a.To, b.To)
	}
	return json.Marshal(a)
}

func earliest(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.Before(*a)) {
		return b
	}
	return a
}

func latest(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.After(*a)) {
		return b
	}
	return a
}

// lookaround is how much quiet a detection window needs on each side, so a
// session never straddles its edge.
func lookaround(r Rules) time.Duration {
	if r.Gap > 0 {
		return time.Duration(r.Gap) * time.Millisecond
	}
	return 10 * time.Minute
}

// Infer is the sessions.infer handler.
func (d Deps) Infer(ctx context.Context, job queue.Job) error {
	var p jobs.InferSessionsPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}
	settings, err := GetSettings(ctx, d.DB, p.OrgID, p.VehicleID)
	if err != nil {
		return err
	}
	rules := rulesOf(settings)

	var from, to time.Time
	if p.Full || p.From == nil || p.To == nil {
		extent, err := d.Signals.Extent(ctx, p.OrgID, p.VehicleID)
		if err != nil {
			return err
		}
		if extent.FirstAt == nil {
			return d.reconcile(ctx, p, Span{Start: 0, End: time.Now().Add(24 * time.Hour).UnixMilli()}, nil, nil, nil, rules)
		}
		from, to = *extent.FirstAt, extent.LastAt.Add(time.Millisecond)
	} else {
		from, to = *p.From, *p.To
	}

	if from, to, err = d.widen(ctx, p, from, to, lookaround(rules)); err != nil {
		return err
	}
	data, err := d.read(ctx, p.OrgID, p.VehicleID, from, to)
	if err != nil {
		return err
	}
	spans := Detect(data.activity, config.Bucket.Milliseconds(), data.fixes, rules)
	return d.reconcile(ctx, p, Span{from.UnixMilli(), to.UnixMilli()}, spans, data.fixes, data.speeds, rules)
}

// widen grows the window until it starts and ends in quiet time and covers
// every inferred session it touches, so detection sees each session whole.
func (d Deps) widen(ctx context.Context, p jobs.InferSessionsPayload, from, to time.Time, quiet time.Duration) (time.Time, time.Time, error) {
	var bounds struct{ First, Last *time.Time }
	err := d.DB.WithContext(ctx).Raw(`
		SELECT min(started_at) AS first, max(ended_at) AS last FROM sessions.sessions
		WHERE vehicle_id = ? AND origin = 'inferred' AND edited_at IS NULL AND dismissed_at IS NULL
			AND started_at < ? AND ended_at > ?`,
		p.VehicleID, to.Add(quiet), from.Add(-quiet)).Scan(&bounds).Error
	if err != nil {
		return from, to, fmt.Errorf("find touched sessions: %w", err)
	}
	if bounds.First != nil && bounds.First.Before(from) {
		from = *bounds.First
	}
	if bounds.Last != nil && bounds.Last.After(to) {
		to = *bounds.Last
	}

	step := max(6*time.Hour, 6*quiet)
	limit := 30 * 24 * time.Hour
	for moved := time.Duration(0); moved < limit; moved += step {
		buckets, err := d.Signals.Activity(ctx, p.OrgID, p.VehicleID, from.Add(-step), from, config.Bucket)
		if err != nil {
			return from, to, err
		}
		next, done := quietBefore(buckets, from.UnixMilli(), quiet.Milliseconds(), config.Bucket.Milliseconds(), from.Add(-step).UnixMilli())
		from = time.UnixMilli(next).UTC()
		if done {
			break
		}
	}
	for moved := time.Duration(0); moved < limit; moved += step {
		buckets, err := d.Signals.Activity(ctx, p.OrgID, p.VehicleID, to, to.Add(step), config.Bucket)
		if err != nil {
			return from, to, err
		}
		next, done := quietAfter(buckets, to.UnixMilli(), quiet.Milliseconds(), config.Bucket.Milliseconds(), to.Add(step).UnixMilli())
		to = time.UnixMilli(next).UTC()
		if done {
			break
		}
	}
	return from, to, nil
}

// quietBefore walks back from edge through buckets (ascending, all before
// edge) and returns where the window should start: just after the first
// silence of at least quiet, or floor when none is found.
func quietBefore(buckets []int64, edge, quiet, bucket, floor int64) (int64, bool) {
	cursor := edge
	for i := len(buckets) - 1; i >= 0; i-- {
		if cursor-(buckets[i]+bucket) > quiet {
			return cursor, true
		}
		cursor = buckets[i]
	}
	if cursor-floor > quiet {
		return cursor, true
	}
	return floor, false
}

func quietAfter(buckets []int64, edge, quiet, bucket, ceiling int64) (int64, bool) {
	cursor := edge
	for _, b := range buckets {
		if b-cursor > quiet {
			return cursor, true
		}
		cursor = b + bucket
	}
	if ceiling-cursor > quiet {
		return cursor, true
	}
	return ceiling, false
}

type data struct {
	activity []int64
	fixes    []Fix
	speeds   [][2]float64
}

func (d Deps) read(ctx context.Context, orgID, vehicleID string, from, to time.Time) (*data, error) {
	out := &data{}
	for start := from; start.Before(to); start = start.Add(config.ReadWindow) {
		end := start.Add(config.ReadWindow)
		if end.After(to) {
			end = to
		}
		buckets, err := d.Signals.Activity(ctx, orgID, vehicleID, start, end, config.Bucket)
		if err != nil {
			return nil, err
		}
		series, err := d.Signals.Series(ctx, orgID, vehicleID,
			[]string{signal.GPSLatitude, signal.GPSLongitude, signal.GPSSpeed}, start, end, config.Bucket)
		if err != nil {
			return nil, err
		}
		out.activity = append(out.activity, buckets...)
		out.fixes = append(out.fixes, fixesOf(series[0].Points, series[1].Points)...)
		out.speeds = append(out.speeds, series[2].Points...)
	}
	return out, nil
}

// reconcile replaces the inferred sessions in window with spans. Locked
// sessions are cut out of the spans first, and each span keeps the ID of
// the existing session it overlaps most, so sessions people link to survive
// a rerun that only nudges their edges.
func (d Deps) reconcile(ctx context.Context, p jobs.InferSessionsPayload, window Span, spans []Span, fixes []Fix, speeds [][2]float64, rules Rules) error {
	return d.tx(ctx, p.VehicleID, func(tx *gorm.DB) error {
		var existing []model.VehicleSession
		err := tx.Where("vehicle_id = ? AND started_at < ? AND ended_at > ?",
			p.VehicleID, time.UnixMilli(window.End), time.UnixMilli(window.Start)).Find(&existing).Error
		if err != nil {
			return fmt.Errorf("load sessions: %w", err)
		}
		var locked []Span
		var owned []model.VehicleSession
		for _, s := range existing {
			if s.Locked() {
				locked = append(locked, spanOf(s))
			} else {
				owned = append(owned, s)
			}
		}
		spans = Subtract(spans, locked, rules.Min)

		used := make([]bool, len(owned))
		now := time.Now().UTC()
		var created, updated int
		for _, span := range spans {
			best, bestOverlap := -1, int64(0)
			for i, s := range owned {
				if o := span.Overlap(spanOf(s)); !used[i] && o > bestOverlap {
					best, bestOverlap = i, o
				}
			}
			stats := statsFor(span, fixes, speeds, rules.JumpMeters)
			if best >= 0 {
				used[best] = true
				err := tx.Model(&model.VehicleSession{}).Where("id = ?", owned[best].ID).Updates(map[string]any{
					"started_at": time.UnixMilli(span.Start).UTC(), "ended_at": time.UnixMilli(span.End).UTC(),
					"distance_m": stats.DistanceM, "max_speed": stats.MaxSpeed, "updated_at": now,
				}).Error
				if err != nil {
					return fmt.Errorf("update session: %w", err)
				}
				updated++
				continue
			}
			s := model.VehicleSession{
				ID: id.New(id.VehicleSession), OrgID: p.OrgID, VehicleID: p.VehicleID, Origin: model.SessionInferred,
				StartedAt: time.UnixMilli(span.Start).UTC(), EndedAt: time.UnixMilli(span.End).UTC(),
				DistanceM: stats.DistanceM, MaxSpeed: stats.MaxSpeed, CreatedAt: now, UpdatedAt: now,
			}
			if err := tx.Create(&s).Error; err != nil {
				return fmt.Errorf("create session: %w", err)
			}
			created++
		}
		var stale []string
		for i, s := range owned {
			if !used[i] {
				stale = append(stale, s.ID)
			}
		}
		if len(stale) > 0 {
			if err := tx.Where("id IN ?", stale).Delete(&model.VehicleSession{}).Error; err != nil {
				return fmt.Errorf("delete sessions: %w", err)
			}
		}
		slog.Info("inferred sessions", "vehicle_id", p.VehicleID, "from", time.UnixMilli(window.Start).UTC(),
			"to", time.UnixMilli(window.End).UTC(), "created", created, "updated", updated, "deleted", len(stale),
			"locked", len(locked))
		return nil
	})
}

func spanOf(s model.VehicleSession) Span {
	return Span{Start: s.StartedAt.UnixMilli(), End: s.EndedAt.UnixMilli()}
}
