package config

import (
	"log/slog"
	"os"
	"strings"

	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gaucho-racing/mapache/pkg/logger"
)

func Verify() {
	if Env == "" {
		Env = "PROD"
	}
	slog.SetDefault(logger.New("admin", IsProduction()))
	if Issuer == "" {
		if IsProduction() {
			slog.Error("AUTH_ISSUER is required when ENV=PROD")
			os.Exit(1)
		}
		Issuer = authtoken.DevIssuer
		slog.Info("AUTH_ISSUER is not set, defaulting to " + Issuer)
	}
	if Port == "" {
		Port = "8081"
		slog.Info("PORT is not set, defaulting to " + Port)
	}
	BasePath = strings.TrimSuffix(BasePath, "/")
	AuthServiceURL = strings.TrimSuffix(AuthServiceURL, "/")
	if AuthServiceURL == "" {
		AuthServiceURL = "http://localhost:8080"
		slog.Info("AUTH_SERVICE_URL is not set, defaulting to " + AuthServiceURL)
	}
	if DatabaseURL == "" {
		DatabaseURL = "postgres://mapache:mapache@localhost:5432/mapache?sslmode=disable"
		slog.Info("DATABASE_URL is not set, defaulting to local postgres")
	}
	if ClickHouseURL == "" {
		slog.Info("CLICKHOUSE_URL is not set, ClickHouse pages are disabled")
	}
	if ValkeyURL == "" {
		slog.Info("VALKEY_URL is not set, rate limit usage is hidden")
	}
}
