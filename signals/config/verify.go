package config

import (
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gaucho-racing/mapache/pkg/logger"
)

func Verify() {
	if Env == "" {
		Env = "PROD"
	}
	slog.SetDefault(logger.New("signals", IsProduction()))
	if Issuer == "" {
		if IsProduction() {
			slog.Error("AUTH_ISSUER is required when ENV=PROD")
			os.Exit(1)
		}
		Issuer = authtoken.DevIssuer
		slog.Info("AUTH_ISSUER is not set, defaulting to " + Issuer)
	}
	if Port == "" {
		Port = "8086"
		slog.Info("PORT is not set, defaulting to " + Port)
	}
	if DatabaseURL == "" {
		DatabaseURL = "postgres://mapache:mapache@localhost:5432/mapache?sslmode=disable"
		slog.Info("DATABASE_URL is not set, defaulting to local postgres")
	}
	if ClickHouseURL == "" {
		ClickHouseURL = "clickhouse://mapache:mapache@localhost:9000/mapache"
		slog.Info("CLICKHOUSE_URL is not set, defaulting to local clickhouse")
	}
	if KafkaBrokers == "" {
		if IsProduction() {
			slog.Error("SIGNALS_KAFKA_BROKERS is required when ENV=PROD")
			os.Exit(1)
		}
		KafkaBrokers = "localhost:9094"
		slog.Info("SIGNALS_KAFKA_BROKERS is not set, defaulting to " + KafkaBrokers)
	}
	if len(KafkaPassword) < 16 {
		slog.Error("SIGNALS_KAFKA_PASSWORD must be at least 16 characters")
		os.Exit(1)
	}
	AuthServiceURL = serviceURL("AUTH_SERVICE_URL", AuthServiceURL, "http://localhost:8080")
	CoreServiceURL = serviceURL("CORE_SERVICE_URL", CoreServiceURL, "http://localhost:8082")

	if v := os.Getenv("SIGNALS_CACHE_TTL"); v != "" {
		ttl, err := time.ParseDuration(v)
		if err != nil || ttl <= 0 {
			slog.Error("SIGNALS_CACHE_TTL must be a positive duration", "value", v)
			os.Exit(1)
		}
		CacheTTL = ttl
	}
}

func serviceURL(name, value, fallback string) string {
	value = strings.TrimSuffix(value, "/")
	if value == "" {
		slog.Info(name + " is not set, defaulting to " + fallback)
		return fallback
	}
	return value
}
