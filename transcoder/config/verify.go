package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/gaucho-racing/mapache/pkg/logger"
)

func Verify() {
	if Env == "" {
		Env = "PROD"
	}
	slog.SetDefault(logger.New("transcoder", IsProduction()))
	if Port == "" {
		Port = "8087"
		slog.Info("PORT is not set, defaulting to " + Port)
	}
	if DatabaseURL == "" {
		DatabaseURL = "postgres://mapache:mapache@localhost:5432/mapache?sslmode=disable"
		slog.Info("DATABASE_URL is not set, defaulting to local postgres")
	}
	if KafkaBrokers == "" {
		if IsProduction() {
			slog.Error("TRANSCODER_KAFKA_BROKERS is required when ENV=PROD")
			os.Exit(1)
		}
		KafkaBrokers = "localhost:9094"
		slog.Info("TRANSCODER_KAFKA_BROKERS is not set, defaulting to " + KafkaBrokers)
	}
	if len(KafkaPassword) < 16 {
		slog.Error("TRANSCODER_KAFKA_PASSWORD must be at least 16 characters")
		os.Exit(1)
	}

	if S3Bucket == "" {
		if IsProduction() {
			slog.Error("MEDIA_S3_BUCKET is required when ENV=PROD")
			os.Exit(1)
		}
		S3Bucket = "mapache-video-local"
		slog.Info("MEDIA_S3_BUCKET is not set, defaulting to " + S3Bucket)
	}
	if S3Region == "" {
		S3Region = "us-west-2"
		slog.Info("MEDIA_S3_REGION is not set, defaulting to " + S3Region)
	}
	S3Endpoint = strings.TrimSuffix(S3Endpoint, "/")
	if (S3AccessKeyID == "") != (S3SecretAccessKey == "") {
		slog.Error("MEDIA_S3_ACCESS_KEY_ID and MEDIA_S3_SECRET_ACCESS_KEY must be set together")
		os.Exit(1)
	}

	Concurrency = positiveInt("TRANSCODER_CONCURRENCY", Concurrency, 1)
	Threads = positiveInt("TRANSCODER_THREADS", Threads, 0)
	MaxQueued = positiveInt("TRANSCODER_MAX_QUEUED", MaxQueued, 1)
	if VAAPIDevice != "" {
		if _, err := os.Stat(VAAPIDevice); err != nil {
			slog.Error("TRANSCODER_VAAPI_DEVICE cannot be opened", "device", VAAPIDevice, "error", err)
			os.Exit(1)
		}
	}
	if WorkDir == "" {
		WorkDir = os.TempDir()
	}
}

func positiveInt(name string, fallback, min int) int {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < min {
		slog.Error(name+" must be a whole number of at least "+strconv.Itoa(min), "value", v)
		os.Exit(1)
	}
	return n
}
