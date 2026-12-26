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
	slog.SetDefault(logger.New("sessions", IsProduction()))
	if Issuer == "" {
		if IsProduction() {
			slog.Error("AUTH_ISSUER is required when ENV=PROD")
			os.Exit(1)
		}
		Issuer = authtoken.DevIssuer
		slog.Info("AUTH_ISSUER is not set, defaulting to " + Issuer)
	}
	AuthServiceURL = serviceURL("AUTH_SERVICE_URL", AuthServiceURL, "http://localhost:8080")
	CoreServiceURL = serviceURL("CORE_SERVICE_URL", CoreServiceURL, "http://localhost:8082")
	SignalsServiceURL = serviceURL("SIGNALS_SERVICE_URL", SignalsServiceURL, "http://localhost:8086")
	if v := os.Getenv("SESSIONS_CACHE_TTL"); v != "" {
		ttl, err := time.ParseDuration(v)
		if err != nil || ttl <= 0 {
			slog.Error("SESSIONS_CACHE_TTL must be a positive duration", "value", v)
			os.Exit(1)
		}
		CacheTTL = ttl
	}
	if Port == "" {
		Port = "8085"
		slog.Info("PORT is not set, defaulting to " + Port)
	}
	if DatabaseURL == "" {
		DatabaseURL = "postgres://mapache:mapache@localhost:5432/mapache?sslmode=disable"
		slog.Info("DATABASE_URL is not set, defaulting to local postgres")
	}
	if KafkaBrokers == "" {
		if IsProduction() {
			slog.Error("SESSIONS_KAFKA_BROKERS is required when ENV=PROD")
			os.Exit(1)
		}
		KafkaBrokers = "localhost:9094"
		slog.Info("SESSIONS_KAFKA_BROKERS is not set, defaulting to " + KafkaBrokers)
	}
	if len(KafkaPassword) < 16 {
		slog.Error("SESSIONS_KAFKA_PASSWORD must be at least 16 characters")
		os.Exit(1)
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
