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
	slog.SetDefault(logger.New("query", IsProduction()))
	if Issuer == "" {
		if IsProduction() {
			slog.Error("AUTH_ISSUER is required when ENV=PROD")
			os.Exit(1)
		}
		Issuer = authtoken.DevIssuer
		slog.Info("AUTH_ISSUER is not set, defaulting to " + Issuer)
	}
	if Port == "" {
		Port = "8087"
		slog.Info("PORT is not set, defaulting to " + Port)
	}
	if ClickHouseURL == "" {
		ClickHouseURL = "clickhouse://mapache:mapache@localhost:9000/mapache"
		slog.Info("CLICKHOUSE_URL is not set, defaulting to local clickhouse")
	}
	if ValkeyURL == "" {
		ValkeyURL = "redis://localhost:6379/0"
		slog.Info("VALKEY_URL is not set, defaulting to " + ValkeyURL)
	}
	AuthServiceURL = serviceURL("AUTH_SERVICE_URL", AuthServiceURL, "http://localhost:8080")
	CoreServiceURL = serviceURL("CORE_SERVICE_URL", CoreServiceURL, "http://localhost:8082")
	SignalsServiceURL = serviceURL("SIGNALS_SERVICE_URL", SignalsServiceURL, "http://localhost:8086")
	CacheTTL = duration("QUERY_CACHE_TTL", CacheTTL)
	LiveTick = duration("QUERY_LIVE_TICK", LiveTick)
}

func duration(name string, fallback time.Duration) time.Duration {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		slog.Error(name+" must be a positive duration", "value", v)
		os.Exit(1)
	}
	return d
}

func serviceURL(name, value, fallback string) string {
	value = strings.TrimSuffix(value, "/")
	if value == "" {
		slog.Info(name + " is not set, defaulting to " + fallback)
		return fallback
	}
	return value
}
