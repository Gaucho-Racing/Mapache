package service

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/gaucho-racing/mapache/query/config"
	"github.com/gaucho-racing/mapache/query/database"
)

type SignalInfo struct {
	Name      string    `json:"name"`
	Readings  uint64    `json:"readings"`
	FirstAt   time.Time `json:"first_at"`
	LastAt    time.Time `json:"last_at"`
	LastValue float64   `json:"last_value"`
	// CANSchemaID is the CAN Database version that decoded the latest
	// reading, empty when it was sent as a signal rather than a frame.
	CANSchemaID string `json:"can_schema_id"`
}

// ListSignals is every signal a vehicle has recorded. Readings are counted
// without FINAL, so one rewritten since the last merge counts twice.
func ListSignals(ctx context.Context, orgID, vehicleID string) ([]SignalInfo, error) {
	rows, err := database.CH.Query(ctx, `
		SELECT name, count(), min(ts), max(ts), argMax(value, ts), argMax(can_schema_id, ts)
		FROM signal
		WHERE org_id = ? AND vehicle_id = ?
		GROUP BY name
		ORDER BY name`, orgID, vehicleID)
	if err != nil {
		return nil, fmt.Errorf("list signals: %w", err)
	}
	defer rows.Close()
	out := []SignalInfo{}
	for rows.Next() {
		var s SignalInfo
		if err := rows.Scan(&s.Name, &s.Readings, &s.FirstAt, &s.LastAt, &s.LastValue, &s.CANSchemaID); err != nil {
			return nil, fmt.Errorf("list signals: %w", err)
		}
		s.FirstAt, s.LastAt = s.FirstAt.UTC(), s.LastAt.UTC()
		out = append(out, s)
	}
	return out, rows.Err()
}

type Extent struct {
	FirstAt *time.Time `json:"first_at"`
	LastAt  *time.Time `json:"last_at"`
}

// ReadExtent is when a vehicle's readings start and end, over every signal.
func ReadExtent(ctx context.Context, orgID, vehicleID string) (*Extent, error) {
	var n uint64
	var first, last time.Time
	err := database.CH.QueryRow(ctx, `
		SELECT count(), min(ts), max(ts) FROM signal WHERE org_id = ? AND vehicle_id = ?`,
		orgID, vehicleID).Scan(&n, &first, &last)
	if err != nil {
		return nil, fmt.Errorf("read extent: %w", err)
	}
	if n == 0 {
		return &Extent{}, nil
	}
	first, last = first.UTC(), last.UTC()
	return &Extent{FirstAt: &first, LastAt: &last}, nil
}

type Window struct {
	From   time.Time
	To     time.Time
	Bucket time.Duration
	// MaxBuckets defaults to config.MaxPoints.
	MaxBuckets int64
	// Fresh reads universal mappings without the cache.
	Fresh bool
}

func (w Window) validate() error {
	limit := w.MaxBuckets
	if limit == 0 {
		limit = config.MaxPoints
	}
	switch {
	case !w.To.After(w.From):
		return invalid("to must be after from")
	case w.Bucket < time.Millisecond:
		return invalid("bucket must be at least 1ms")
	case int64(w.To.Sub(w.From)/w.Bucket) > limit:
		return invalid("range holds more than %d buckets; use a wider bucket", limit)
	}
	return nil
}

type Series struct {
	Name   string `json:"name"`
	Source Source `json:"source"`
	// Points are [unix ms, value] pairs, one per bucket with readings, the
	// bucket's average.
	Points [][2]float64 `json:"points"`
}

func ReadSeries(ctx context.Context, orgID, vehicleID string, names []string, w Window) ([]Series, error) {
	if len(names) == 0 || len(names) > 16 {
		return nil, invalid("ask for 1 to 16 signals")
	}
	if err := w.validate(); err != nil {
		return nil, err
	}
	sources, err := resolve(ctx, orgID, vehicleID, names, w.Fresh)
	if err != nil {
		return nil, err
	}
	var raw []string
	for _, s := range sources {
		if !slices.Contains(raw, s.Name) {
			raw = append(raw, s.Name)
		}
	}
	rows, err := database.CH.Query(ctx, `
		SELECT name, toUnixTimestamp64Milli(toStartOfInterval(ts, toIntervalMillisecond(?))) AS bucket, avg(value)
		FROM signal
		WHERE org_id = ? AND vehicle_id = ? AND name IN ? AND ts >= ? AND ts < ?
		GROUP BY name, bucket
		ORDER BY name, bucket`,
		w.Bucket.Milliseconds(), orgID, vehicleID, raw, w.From, w.To)
	if err != nil {
		return nil, fmt.Errorf("read series: %w", err)
	}
	defer rows.Close()
	byRaw := map[string][][2]float64{}
	for rows.Next() {
		var name string
		var bucket int64
		var value float64
		if err := rows.Scan(&name, &bucket, &value); err != nil {
			return nil, fmt.Errorf("read series: %w", err)
		}
		byRaw[name] = append(byRaw[name], [2]float64{float64(bucket), value})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read series: %w", err)
	}
	out := make([]Series, len(names))
	for i, n := range names {
		src := sources[n]
		points := make([][2]float64, len(byRaw[src.Name]))
		for j, p := range byRaw[src.Name] {
			points[j] = [2]float64{p[0], src.apply(p[1])}
		}
		out[i] = Series{Name: n, Source: src, Points: points}
	}
	return out, nil
}

// ReadActivity is the start of every bucket in which the vehicle recorded
// anything at all, in unix ms.
func ReadActivity(ctx context.Context, orgID, vehicleID string, w Window) ([]int64, error) {
	if err := w.validate(); err != nil {
		return nil, err
	}
	rows, err := database.CH.Query(ctx, `
		SELECT DISTINCT toUnixTimestamp64Milli(toStartOfInterval(ts, toIntervalMillisecond(?))) AS bucket
		FROM signal
		WHERE org_id = ? AND vehicle_id = ? AND ts >= ? AND ts < ?
		ORDER BY bucket`,
		w.Bucket.Milliseconds(), orgID, vehicleID, w.From, w.To)
	if err != nil {
		return nil, fmt.Errorf("read activity: %w", err)
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var b int64
		if err := rows.Scan(&b); err != nil {
			return nil, fmt.Errorf("read activity: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
