package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

type Range struct {
	From   time.Time
	To     time.Time
	Bucket time.Duration
}

var ranges = map[string]struct{ span, bucket time.Duration }{
	"1h":  {time.Hour, time.Minute},
	"6h":  {6 * time.Hour, 5 * time.Minute},
	"24h": {24 * time.Hour, 15 * time.Minute},
	"7d":  {7 * 24 * time.Hour, 2 * time.Hour},
}

// ParseRange ends the range at the close of the current bucket, so the last
// point fills in as activity arrives.
func ParseRange(name string, now time.Time) (Range, bool) {
	r, ok := ranges[name]
	if !ok {
		return Range{}, false
	}
	to := now.UTC().Truncate(r.bucket).Add(r.bucket)
	return Range{From: to.Add(-r.span), To: to, Bucket: r.bucket}, true
}

func (r Range) buckets() int { return int(r.To.Sub(r.From) / r.Bucket) }

type Counts struct {
	Messages uint64 `json:"messages"`
	Flagged  uint64 `json:"flagged"`
	Refused  uint64 `json:"refused"`
	Accepted uint64 `json:"accepted"`
	Rejected uint64 `json:"rejected"`
	Bytes    uint64 `json:"bytes"`
}

type StreamActivity struct {
	VehicleID string     `json:"vehicle_id"`
	DeviceID  string     `json:"device_id"`
	Transport string     `json:"transport"`
	LastAt    *time.Time `json:"last_at"`
	Counts
	AcceptedSeries []uint64 `json:"accepted_series"`
	FlaggedSeries  []uint64 `json:"flagged_series"`
}

type Activity struct {
	From          time.Time        `json:"from"`
	To            time.Time        `json:"to"`
	BucketSeconds int              `json:"bucket_seconds"`
	Streams       []StreamActivity `json:"streams"`
}

type streamKey struct{ vehicle, device, transport string }

// ReadActivity returns every stream of the organization, or of one device when
// deviceID is set, that was ever active, with its counts over the range and per
// bucket. Streams idle for the whole range still appear, with zeros and when
// they were last seen.
func ReadActivity(ctx context.Context, conn driver.Conn, orgID, deviceID string, rng Range) (*Activity, error) {
	n := rng.buckets()
	streams := map[streamKey]*StreamActivity{}
	var order []streamKey
	stream := func(k streamKey) *StreamActivity {
		s := streams[k]
		if s == nil {
			s = &StreamActivity{VehicleID: k.vehicle, DeviceID: k.device, Transport: k.transport,
				AcceptedSeries: make([]uint64, n), FlaggedSeries: make([]uint64, n)}
			streams[k] = s
			order = append(order, k)
		}
		return s
	}

	scope, scopeArgs := "org_id = ?", []any{orgID}
	if deviceID != "" {
		scope, scopeArgs = "org_id = ? AND device_id = ?", []any{orgID, deviceID}
	}

	rows, err := conn.Query(ctx, `
		SELECT vehicle_id, device_id, transport, max(last_at)
		FROM ingest_activity
		WHERE `+scope+`
		GROUP BY vehicle_id, device_id, transport
		ORDER BY max(last_at) DESC`, scopeArgs...)
	if err != nil {
		return nil, fmt.Errorf("query streams: %w", err)
	}
	for rows.Next() {
		var k streamKey
		var last time.Time
		if err := rows.Scan(&k.vehicle, &k.device, &k.transport, &last); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan stream: %w", err)
		}
		last = last.UTC()
		stream(k).LastAt = &last
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read streams: %w", err)
	}

	bucket := int64(rng.Bucket.Seconds())
	rows, err = conn.Query(ctx, `
		SELECT vehicle_id, device_id, transport,
			intDiv(toUnixTimestamp(minute) - ?, ?) AS bucket,
			sum(messages), sum(flagged), sum(refused), sum(accepted), sum(rejected), sum(bytes), max(last_at)
		FROM ingest_activity
		WHERE `+scope+` AND minute >= ? AND minute < ?
		GROUP BY vehicle_id, device_id, transport, bucket`,
		append(append([]any{rng.From.Unix(), bucket}, scopeArgs...), rng.From, rng.To)...)
	if err != nil {
		return nil, fmt.Errorf("query activity: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var k streamKey
		var i int64
		var c Counts
		var last time.Time
		if err := rows.Scan(&k.vehicle, &k.device, &k.transport, &i, &c.Messages, &c.Flagged, &c.Refused, &c.Accepted, &c.Rejected, &c.Bytes, &last); err != nil {
			return nil, fmt.Errorf("scan activity: %w", err)
		}
		s := stream(k)
		// A flush between the two queries can add activity the first one missed.
		if last = last.UTC(); s.LastAt == nil || last.After(*s.LastAt) {
			s.LastAt = &last
		}
		s.Messages += c.Messages
		s.Flagged += c.Flagged
		s.Refused += c.Refused
		s.Accepted += c.Accepted
		s.Rejected += c.Rejected
		s.Bytes += c.Bytes
		if i >= 0 && i < int64(n) {
			s.AcceptedSeries[i] += c.Accepted
			s.FlaggedSeries[i] += c.Flagged
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read activity: %w", err)
	}

	out := &Activity{From: rng.From, To: rng.To, BucketSeconds: int(bucket), Streams: make([]StreamActivity, 0, len(order))}
	for _, k := range order {
		out.Streams = append(out.Streams, *streams[k])
	}
	return out, nil
}

type ProblemView struct {
	At        time.Time  `json:"at"`
	VehicleID string     `json:"vehicle_id"`
	DeviceID  string     `json:"device_id"`
	KeyID     string     `json:"key_id"`
	Transport string     `json:"transport"`
	Kind      string     `json:"kind"`
	Message   string     `json:"message"`
	UploadID  string     `json:"upload_id"`
	Accepted  uint32     `json:"accepted"`
	Rejected  uint32     `json:"rejected"`
	Errors    []RowError `json:"errors"`
}

type ProblemFilter struct {
	From      time.Time
	Before    *time.Time
	VehicleID string
	DeviceID  string
	Transport string
	Limit     int
}

// ReadProblems lists the newest sampled problems first. Pass the oldest
// returned at as Before to page further back.
func ReadProblems(ctx context.Context, conn driver.Conn, orgID string, f ProblemFilter) ([]ProblemView, error) {
	query := `
		SELECT at, vehicle_id, device_id, key_id, transport, kind, message, upload_id, accepted, rejected, errors
		FROM ingest_problem
		WHERE org_id = ? AND at >= ?`
	args := []any{orgID, f.From}
	if f.Before != nil {
		query += " AND at < fromUnixTimestamp64Micro(?, 'UTC')"
		args = append(args, f.Before.UnixMicro())
	}
	for _, filter := range []struct{ column, value string }{
		{"vehicle_id", f.VehicleID}, {"device_id", f.DeviceID}, {"transport", f.Transport},
	} {
		if filter.value != "" {
			query += " AND " + filter.column + " = ?"
			args = append(args, filter.value)
		}
	}
	query += " ORDER BY at DESC LIMIT ?"
	args = append(args, f.Limit)

	rows, err := conn.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query problems: %w", err)
	}
	defer rows.Close()
	out := []ProblemView{}
	for rows.Next() {
		var p ProblemView
		var errs string
		if err := rows.Scan(&p.At, &p.VehicleID, &p.DeviceID, &p.KeyID, &p.Transport, &p.Kind, &p.Message, &p.UploadID,
			&p.Accepted, &p.Rejected, &errs); err != nil {
			return nil, fmt.Errorf("scan problem: %w", err)
		}
		p.At = p.At.UTC()
		if err := json.Unmarshal([]byte(errs), &p.Errors); err != nil || p.Errors == nil {
			p.Errors = []RowError{}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
