package database

import (
	"log/slog"
	"os"
	"time"

	"github.com/gaucho-racing/mapache/transcoder/config"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

var DB *gorm.DB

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
