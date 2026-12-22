package service

import (
	"context"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

type VehicleSummary struct {
	Signals        uint64     `json:"signals"`
	UniqueSignals  uint64     `json:"unique_signals"`
	FirstReadingAt *time.Time `json:"first_reading_at"`
	LastReadingAt  *time.Time `json:"last_reading_at"`
	Uploads        uint64     `json:"uploads"`
	UploadsWeek    uint64     `json:"uploads_week"`
	Bytes          uint64     `json:"bytes"`
	BytesWeek      uint64     `json:"bytes_week"`
	Devices        uint64     `json:"devices"`
	LastUploadAt   *time.Time `json:"last_upload_at"`
	LastTransport  string     `json:"last_transport"`
}

// ReadVehicleSummary counts a vehicle's stored signals and the uploads that
// brought them, which only go back as far as activity is kept. Signals are
// counted without FINAL, so a reading rewritten since the last merge counts
// twice until it merges.
func ReadVehicleSummary(ctx context.Context, conn driver.Conn, orgID, vehicleID string, now time.Time) (*VehicleSummary, error) {
	var s VehicleSummary
	var first, last time.Time
	err := conn.QueryRow(ctx, `
		SELECT count(), uniqExact(name), min(ts), max(ts)
		FROM signal
		WHERE org_id = ? AND vehicle_id = ?`, orgID, vehicleID).Scan(&s.Signals, &s.UniqueSignals, &first, &last)
	if err != nil {
		return nil, fmt.Errorf("query vehicle signals: %w", err)
	}
	if s.Signals > 0 {
		first, last = first.UTC(), last.UTC()
		s.FirstReadingAt, s.LastReadingAt = &first, &last
	}

	week := now.UTC().Add(-7 * 24 * time.Hour)
	var lastUpload time.Time
	err = conn.QueryRow(ctx, `
		SELECT sum(messages), sumIf(messages, minute >= ?), sum(bytes), sumIf(bytes, minute >= ?),
			uniqExact(device_id), max(last_at), argMax(transport, last_at)
		FROM ingest_activity
		WHERE org_id = ? AND vehicle_id = ?`, week, week, orgID, vehicleID).
		Scan(&s.Uploads, &s.UploadsWeek, &s.Bytes, &s.BytesWeek, &s.Devices, &lastUpload, &s.LastTransport)
	if err != nil {
		return nil, fmt.Errorf("query vehicle activity: %w", err)
	}
	if s.Uploads > 0 {
		lastUpload = lastUpload.UTC()
		s.LastUploadAt = &lastUpload
	}
	return &s, nil
}
