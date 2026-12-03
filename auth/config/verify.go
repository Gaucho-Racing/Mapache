package config

import (
	"log/slog"
	"os"

	"github.com/gaucho-racing/mapache/pkg/logger"
)

func Verify() {
	if Env == "" {
		Env = "PROD"
	}
	slog.SetDefault(logger.New("auth", IsProduction()))
	if Port == "" {
		Port = "8080"
		slog.Info("PORT is not set, defaulting to " + Port)
	}
	if DatabaseURL == "" {
		DatabaseURL = "postgres://mapache:mapache@localhost:5432/mapache?sslmode=disable"
		slog.Info("DATABASE_URL is not set, defaulting to local postgres")
	}
	if SigningKey == "" && IsProduction() {
		slog.Error("AUTH_SIGNING_KEY is required when ENV=PROD")
		os.Exit(1)
	}
}
