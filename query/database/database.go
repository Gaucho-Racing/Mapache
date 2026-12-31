package database

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/gaucho-racing/mapache/pkg/chtls"
	"github.com/gaucho-racing/mapache/query/config"
	"github.com/valkey-io/valkey-go"
)

var CH driver.Conn

func InitClickHouse() {
	opts, err := clickhouse.ParseDSN(config.ClickHouseURL)
	if err != nil {
		slog.Error("invalid CLICKHOUSE_URL", "error", err)
		os.Exit(1)
	}
	if opts.TLS, err = chtls.Verify(opts.TLS, config.ClickHouseCA); err != nil {
		slog.Error("invalid CLICKHOUSE_CA", "error", err)
		os.Exit(1)
	}
	for attempt := 1; ; attempt++ {
		conn, err := clickhouse.Open(opts)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err = conn.Ping(ctx)
			cancel()
			if err == nil {
				slog.Info("Connected to clickhouse")
				CH = conn
				return
			}
			conn.Close()
		}
		if attempt == 5 {
			slog.Error("failed to connect clickhouse after 5 attempts", "error", err)
			os.Exit(1)
		}
		slog.Error("failed to connect clickhouse, retrying in 5s...", "error", err)
		time.Sleep(5 * time.Second)
	}
}

// ClickHouseSchemaVersion reads the goose version table the migrator keeps in
// ClickHouse.
func ClickHouseSchemaVersion(ctx context.Context) (int64, error) {
	var exists uint8
	if err := CH.QueryRow(ctx, "EXISTS TABLE goose_db_version").Scan(&exists); err != nil {
		return 0, err
	}
	if exists == 0 {
		return 0, nil
	}
	var version int64
	err := CH.QueryRow(ctx, "SELECT toInt64(max(version_id)) FROM goose_db_version WHERE is_applied").Scan(&version)
	return version, err
}

var Valkey valkey.Client

func InitValkey() {
	opts, err := valkey.ParseURL(config.ValkeyURL)
	if err != nil {
		slog.Error("invalid VALKEY_URL", "error", err)
		os.Exit(1)
	}
	for attempt := 1; ; attempt++ {
		client, err := valkey.NewClient(opts)
		if err == nil {
			slog.Info("Connected to valkey")
			Valkey = client
			return
		}
		if attempt == 5 {
			slog.Error("failed to connect valkey after 5 attempts", "error", err)
			os.Exit(1)
		}
		slog.Error("failed to connect valkey, retrying in 5s...", "error", err)
		time.Sleep(5 * time.Second)
	}
}
