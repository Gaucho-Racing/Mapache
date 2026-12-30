package service

import (
	"context"
	"fmt"
	"slices"
	"time"
)

var ActivityRanges = []string{"1h", "24h", "7d", "30d"}

var activitySpans = map[string]time.Duration{
	"1h": time.Hour, "24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour,
}

var Transports = []string{"http", "mqtt", "kafka"}

var ProblemKinds = []string{"invalid_signals", "invalid_frames", "malformed", "too_large", "rate_limited", "credential", "unavailable"}

type IngestFilter struct {
	OrgID     string
	VehicleID string
	DeviceID  string
	Transport string
	Kind      string
	Range     string
}

func (f IngestFilter) span() time.Duration {
	if d, ok := activitySpans[f.Range]; ok {
		return d
	}
	return 24 * time.Hour
}

func (f IngestFilter) where(skipKind bool) (string, []any) {
	clause, args := "1 = 1", []any{}
	for _, c := range []struct{ column, value string }{
		{"org_id", f.OrgID}, {"vehicle_id", f.VehicleID}, {"device_id", f.DeviceID}, {"transport", f.Transport},
	} {
		if c.value != "" {
			clause += " AND " + c.column + " = ?"
			args = append(args, c.value)
		}
	}
	if !skipKind && f.Kind != "" {
		clause += " AND kind = ?"
		args = append(args, f.Kind)
	}
	return clause, args
}

type Stream struct {
	OrgID       string
	VehicleID   string
	DeviceID    string
	Transport   string
	Messages    int64
	Flagged     int64
	Refused     int64
	Accepted    int64
	Rejected    int64
	Bytes       int64
	LastAt      time.Time
	OrgName     string
	VehicleName string
	DeviceName  string
}

type IngestTotals struct {
	Messages int64
	Flagged  int64
	Refused  int64
	Accepted int64
	Rejected int64
	Bytes    int64
}

// ListStreams sums ingest activity per stream over the filter's range,
// busiest first.
func ListStreams(ctx context.Context, f IngestFilter) ([]Stream, IngestTotals, error) {
	var totals IngestTotals
	db, err := clickHouse()
	if err != nil {
		return nil, totals, err
	}
	where, args := f.where(true)
	args = append(args, time.Now().Add(-f.span()).UTC())
	rows, err := db.QueryContext(ctx, `
		SELECT org_id, vehicle_id, device_id, transport,
			toInt64(sum(messages)), toInt64(sum(flagged)), toInt64(sum(refused)),
			toInt64(sum(accepted)), toInt64(sum(rejected)), toInt64(sum(bytes)), max(last_at)
		FROM ingest_activity
		WHERE `+where+` AND minute >= ?
		GROUP BY org_id, vehicle_id, device_id, transport
		ORDER BY sum(messages) DESC
		LIMIT 500`, args...)
	if err != nil {
		return nil, totals, fmt.Errorf("list ingest activity: %w", err)
	}
	defer rows.Close()
	var streams []Stream
	for rows.Next() {
		var s Stream
		if err := rows.Scan(&s.OrgID, &s.VehicleID, &s.DeviceID, &s.Transport,
			&s.Messages, &s.Flagged, &s.Refused, &s.Accepted, &s.Rejected, &s.Bytes, &s.LastAt); err != nil {
			return nil, totals, fmt.Errorf("scan ingest activity: %w", err)
		}
		totals.Messages += s.Messages
		totals.Flagged += s.Flagged
		totals.Refused += s.Refused
		totals.Accepted += s.Accepted
		totals.Rejected += s.Rejected
		totals.Bytes += s.Bytes
		streams = append(streams, s)
	}
	if err := rows.Err(); err != nil {
		return nil, totals, err
	}
	var ids []string
	for _, s := range streams {
		ids = append(ids, s.OrgID, s.VehicleID, s.DeviceID)
	}
	slices.Sort(ids)
	labels, err := Labels(ctx, slices.Compact(ids))
	if err != nil {
		return nil, totals, err
	}
	for i := range streams {
		streams[i].OrgName = labels[streams[i].OrgID]
		streams[i].VehicleName = labels[streams[i].VehicleID]
		streams[i].DeviceName = labels[streams[i].DeviceID]
	}
	return streams, totals, nil
}

type Problem struct {
	At          time.Time
	OrgID       string
	VehicleID   string
	DeviceID    string
	KeyID       string
	Transport   string
	Kind        string
	Message     string
	UploadID    string
	Accepted    int64
	Rejected    int64
	Errors      string
	VehicleName string
	DeviceName  string
}

// ListProblems pages ingest problems newest first. ClickHouse keeps them for
// 7 days.
func ListProblems(ctx context.Context, f IngestFilter, page int) ([]Problem, bool, error) {
	db, err := clickHouse()
	if err != nil {
		return nil, false, err
	}
	where, args := f.where(false)
	args = append(args, PageSize+1, offset(page))
	rows, err := db.QueryContext(ctx, `
		SELECT at, org_id, vehicle_id, device_id, key_id, transport, kind, message, upload_id,
			toInt64(accepted), toInt64(rejected), errors
		FROM ingest_problem
		WHERE `+where+`
		ORDER BY at DESC
		LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list ingest problems: %w", err)
	}
	defer rows.Close()
	var problems []Problem
	for rows.Next() {
		var p Problem
		if err := rows.Scan(&p.At, &p.OrgID, &p.VehicleID, &p.DeviceID, &p.KeyID, &p.Transport, &p.Kind, &p.Message,
			&p.UploadID, &p.Accepted, &p.Rejected, &p.Errors); err != nil {
			return nil, false, fmt.Errorf("scan ingest problem: %w", err)
		}
		problems = append(problems, p)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	problems, more := trimPage(problems)
	var ids []string
	for _, p := range problems {
		ids = append(ids, p.VehicleID, p.DeviceID)
	}
	slices.Sort(ids)
	labels, err := Labels(ctx, slices.Compact(ids))
	if err != nil {
		return nil, false, err
	}
	for i := range problems {
		problems[i].VehicleName = labels[problems[i].VehicleID]
		problems[i].DeviceName = labels[problems[i].DeviceID]
	}
	return problems, more, nil
}

type SignalSummary struct {
	Signals int64
	Names   int64
	FirstAt *time.Time
	LastAt  *time.Time
}

// GetSignalSummary reads straight from the signal table, so it counts
// replaced readings until merges collapse them.
func GetSignalSummary(ctx context.Context, orgID, vehicleID string) (*SignalSummary, error) {
	db, err := clickHouse()
	if err != nil {
		return nil, err
	}
	var s SignalSummary
	var first, last time.Time
	err = db.QueryRowContext(ctx, `
		SELECT toInt64(count()), toInt64(uniqExact(name)), min(ts), max(ts)
		FROM signal WHERE org_id = ? AND vehicle_id = ?`, orgID, vehicleID).
		Scan(&s.Signals, &s.Names, &first, &last)
	if err != nil {
		return nil, fmt.Errorf("summarize signals of %s: %w", vehicleID, err)
	}
	if s.Signals > 0 {
		s.FirstAt, s.LastAt = &first, &last
	}
	return &s, nil
}
