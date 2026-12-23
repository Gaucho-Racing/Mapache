package database

import (
	"database/sql"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gaucho-racing/mapache/admin/config"
	"github.com/gaucho-racing/mapache/pkg/chtls"
	"github.com/valkey-io/valkey-go"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

var DB *gorm.DB

// CH is nil when CLICKHOUSE_URL is unset. It connects lazily, so an
// unreachable ClickHouse never keeps admin from starting.
var CH *sql.DB

func Init() {
	for attempt := 1; ; attempt++ {
		db, err := gorm.Open(postgres.Open(config.DatabaseURL), &gorm.Config{
			Logger:         gormlogger.Discard,
			TranslateError: true,
		})
		if err == nil {
			slog.Info("Connected to database")
			DB = db
			return
		}
		if attempt == 5 {
			slog.Error("failed to connect database after 5 attempts", "error", err)
			os.Exit(1)
		}
		slog.Error("failed to connect database, retrying in 5s...", "error", err)
		time.Sleep(5 * time.Second)
	}
}

func InitClickHouse() {
	if config.ClickHouseURL == "" {
		return
	}
	opts, err := clickhouse.ParseDSN(config.ClickHouseURL)
	if err != nil {
		slog.Error("invalid CLICKHOUSE_URL", "error", err)
		os.Exit(1)
	}
	if opts.TLS, err = chtls.Verify(opts.TLS, config.ClickHouseCA); err != nil {
		slog.Error("invalid CLICKHOUSE_CA", "error", err)
		os.Exit(1)
	}
	CH = clickhouse.OpenDB(opts)
}

var (
	valkeyMu     sync.Mutex
	valkeyClient valkey.Client
)

// Valkey connects on first use and retries on later calls, so an unreachable
// Valkey never keeps admin from starting. It returns nil when VALKEY_URL is unset.
func Valkey() (valkey.Client, error) {
	if config.ValkeyURL == "" {
		return nil, nil
	}
	valkeyMu.Lock()
	defer valkeyMu.Unlock()
	if valkeyClient != nil {
		return valkeyClient, nil
	}
	opts, err := valkey.ParseURL(config.ValkeyURL)
	if err != nil {
		return nil, err
	}
	opts.Dialer.Timeout = 2 * time.Second
	client, err := valkey.NewClient(opts)
	if err != nil {
		return nil, err
	}
	valkeyClient = client
	return client, nil
}
