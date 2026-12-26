package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gaucho-racing/mapache/pkg/logger"
)

func Verify() {
	if Env == "" {
		Env = "PROD"
	}
	slog.SetDefault(logger.New("ingest", IsProduction()))
	if Issuer == "" {
		if IsProduction() {
			slog.Error("AUTH_ISSUER is required when ENV=PROD")
			os.Exit(1)
		}
		Issuer = authtoken.DevIssuer
		slog.Info("AUTH_ISSUER is not set, defaulting to " + Issuer)
	}
	if Port == "" {
		Port = "8083"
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

	if v := os.Getenv("INGEST_CACHE_TTL"); v != "" {
		ttl, err := time.ParseDuration(v)
		if err != nil || ttl <= 0 {
			slog.Error("INGEST_CACHE_TTL must be a positive duration", "value", v)
			os.Exit(1)
		}
		CacheTTL = ttl
	}
	if v := os.Getenv("INGEST_ACTIVITY_FLUSH_INTERVAL"); v != "" {
		interval, err := time.ParseDuration(v)
		if err != nil || interval <= 0 {
			slog.Error("INGEST_ACTIVITY_FLUSH_INTERVAL must be a positive duration", "value", v)
			os.Exit(1)
		}
		ActivityFlushInterval = interval
	}
	if v := os.Getenv("INGEST_SESSIONS_FLUSH_INTERVAL"); v != "" {
		interval, err := time.ParseDuration(v)
		if err != nil || interval <= 0 {
			slog.Error("INGEST_SESSIONS_FLUSH_INTERVAL must be a positive duration", "value", v)
			os.Exit(1)
		}
		SessionsFlushInterval = interval
	}
	positiveInt("INGEST_MAX_CONCURRENT_UPLOADS", &MaxConcurrentUploads)

	if MQTTURL == "" {
		slog.Info("INGEST_MQTT_URL is not set, MQTT ingest is off")
	} else if len(MQTTPassword) < 16 {
		slog.Error("INGEST_MQTT_PASSWORD must be at least 16 characters when INGEST_MQTT_URL is set")
		os.Exit(1)
	}
	if KafkaBrokers == "" {
		slog.Info("INGEST_KAFKA_BROKERS is not set, Kafka ingest and session detection are off")
	} else if len(KafkaPassword) < 16 {
		slog.Error("INGEST_KAFKA_PASSWORD must be at least 16 characters when INGEST_KAFKA_BROKERS is set")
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

func positiveInt(name string, target *int) {
	v := os.Getenv(name)
	if v == "" {
		return
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		slog.Error(name+" must be a positive integer", "value", v)
		os.Exit(1)
	}
	*target = n
}
