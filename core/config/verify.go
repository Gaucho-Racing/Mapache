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
	slog.SetDefault(logger.New("core", IsProduction()))
	if Port == "" {
		Port = "8082"
		slog.Info("PORT is not set, defaulting to " + Port)
	}
	if DatabaseURL == "" {
		DatabaseURL = "postgres://mapache:mapache@localhost:5432/mapache?sslmode=disable"
		slog.Info("DATABASE_URL is not set, defaulting to local postgres")
	}
	AuthServiceURL = strings.TrimSuffix(AuthServiceURL, "/")
	if AuthServiceURL == "" {
		AuthServiceURL = "http://localhost:8080"
		slog.Info("AUTH_SERVICE_URL is not set, defaulting to " + AuthServiceURL)
	}
}
