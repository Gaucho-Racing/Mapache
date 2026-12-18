package database

import (
	"database/sql"
	"log/slog"
	"os"
	"time"

	_ "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gaucho-racing/mapache/admin/config"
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
	db, err := sql.Open("clickhouse", config.ClickHouseURL)
	if err != nil {
		slog.Error("invalid CLICKHOUSE_URL", "error", err)
		os.Exit(1)
	}
	CH = db
}
