package config

import (
	"log/slog"
	"strings"

	"github.com/gaucho-racing/mapache/pkg/logger"
)

func Verify() {
	if Env == "" {
		Env = "PROD"
	}
	slog.SetDefault(logger.New("admin", IsProduction()))
	if Port == "" {
		Port = "8081"
		slog.Info("PORT is not set, defaulting to " + Port)
	}
	BasePath = strings.TrimSuffix(BasePath, "/")
	if DatabaseURL == "" {
		DatabaseURL = "postgres://mapache:mapache@localhost:5432/mapache?sslmode=disable"
		slog.Info("DATABASE_URL is not set, defaulting to local postgres")
	}
}
