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
	slog.SetDefault(logger.New("sessions", IsProduction()))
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
