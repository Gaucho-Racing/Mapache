package migrate

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/url"
	"os"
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
