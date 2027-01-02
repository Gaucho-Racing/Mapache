package migrate

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"

	_ "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gaucho-racing/ulid-go"
)

func freshClickHouse(t *testing.T) *sql.DB {
	t.Helper()
	adminURL := os.Getenv("TEST_CLICKHOUSE_URL")
	if adminURL == "" {
		t.Skip("TEST_CLICKHOUSE_URL not set; skipping clickhouse integration test")
	}
	ctx := context.Background()

	admin, err := sql.Open("clickhouse", adminURL)
	if err != nil {
		t.Fatalf("open admin connection: %v", err)
	}
	t.Cleanup(func() { admin.Close() })

	name := "mapache_test_" + ulid.Make().String()
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database %s: %v", name, err)
	}

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("parse TEST_CLICKHOUSE_URL: %v", err)
	}
	u.Path = "/" + name
	db, err := sql.Open("clickhouse", u.String())
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		db.Close()
		if _, err := admin.ExecContext(ctx, "DROP DATABASE IF EXISTS "+name); err != nil {
			t.Errorf("drop database %s: %v", name, err)
		}
	})
	return db
}

func TestClickHouseMigrationsRoundTrip(t *testing.T) {
	db := freshClickHouse(t)
	ctx := context.Background()
	p, err := NewClickHouse(db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewClickHouse: %v", err)
	}

	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}
	if _, err := p.DownTo(ctx, 0); err != nil {
		t.Fatalf("down to 0: %v", err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up after full rollback: %v", err)
	}
}

func TestSignalConstraints(t *testing.T) {
	db := freshClickHouse(t)
	ctx := context.Background()
	p, err := NewClickHouse(db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewClickHouse: %v", err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}

	insert := func(deviceID string) error {
		_, err := db.ExecContext(ctx, `
			INSERT INTO signal (org_id, vehicle_id, name, ts, value, device_id, uploader_id, upload_id)
			VALUES ('org_1', 'veh_1', 'inverter.motor_temp', '2026-12-20 00:00:00', 61.5, ?, 'ent_1', 'upl_1')`, deviceID)
		return err
	}
	for _, ok := range []string{"", "ent_01kd0000000000000000000000"} {
		if err := insert(ok); err != nil {
			t.Errorf("device_id %q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"tcm-26", "veh_1"} {
		if err := insert(bad); err == nil {
			t.Errorf("device_id %q accepted", bad)
		}
	}
}

func TestCANFrameConstraints(t *testing.T) {
	db := freshClickHouse(t)
	ctx := context.Background()
	p, err := NewClickHouse(db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewClickHouse: %v", err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}

	insert := func(id uint32, extended bool, data string) error {
		_, err := db.ExecContext(ctx, `
			INSERT INTO can_frame (org_id, vehicle_id, ts, bus, can_id, extended, data, device_id, uploader_id, upload_id)
			VALUES ('org_1', 'veh_1', '2026-12-20 00:00:00', 0, ?, ?, unhex(?), '', 'ent_1', 'upl_1')`, id, extended, data)
		return err
	}
	for _, ok := range []struct {
		id       uint32
		extended bool
		data     string
	}{{0x7FF, false, "0102"}, {0x1FFFFFFF, true, ""}, {0x100, false, strings.Repeat("00", 64)}} {
		if err := insert(ok.id, ok.extended, ok.data); err != nil {
			t.Errorf("frame %#x extended=%v (%d bytes) rejected: %v", ok.id, ok.extended, len(ok.data)/2, err)
		}
	}
	insertISOTP := func(data string) error {
		_, err := db.ExecContext(ctx, `
			INSERT INTO can_frame (org_id, vehicle_id, ts, bus, can_id, extended, data, isotp, device_id, uploader_id, upload_id)
			VALUES ('org_1', 'veh_1', '2026-12-20 00:00:00', 0, 2024, false, unhex(?), true, '', 'ent_1', 'upl_1')`, data)
		return err
	}
	if err := insertISOTP(strings.Repeat("00", 91)); err != nil {
		t.Errorf("91-byte ISO-TP payload rejected: %v", err)
	}
	if err := insertISOTP(strings.Repeat("00", 4096)); err == nil {
		t.Error("4096-byte ISO-TP payload accepted")
	}
	for _, bad := range []struct {
		id       uint32
		extended bool
		data     string
	}{{0x800, false, "00"}, {0x20000000, true, "00"}, {0x100, false, strings.Repeat("00", 9)}} {
		if err := insert(bad.id, bad.extended, bad.data); err == nil {
			t.Errorf("frame %#x extended=%v (%d bytes) accepted", bad.id, bad.extended, len(bad.data)/2)
		}
	}
}
