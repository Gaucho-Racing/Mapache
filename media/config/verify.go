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
	slog.SetDefault(logger.New("media", IsProduction()))
	if Issuer == "" {
		if IsProduction() {
			slog.Error("AUTH_ISSUER is required when ENV=PROD")
			os.Exit(1)
		}
		Issuer = authtoken.DevIssuer
		slog.Info("AUTH_ISSUER is not set, defaulting to " + Issuer)
	}
	if Port == "" {
		Port = "8084"
		slog.Info("PORT is not set, defaulting to " + Port)
	}
	if DatabaseURL == "" {
		DatabaseURL = "postgres://mapache:mapache@localhost:5432/mapache?sslmode=disable"
		slog.Info("DATABASE_URL is not set, defaulting to local postgres")
	}
	AuthServiceURL = serviceURL("AUTH_SERVICE_URL", AuthServiceURL, "http://localhost:8080")
	CoreServiceURL = serviceURL("CORE_SERVICE_URL", CoreServiceURL, "http://localhost:8082")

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
	S3PublicEndpoint = strings.TrimSuffix(S3PublicEndpoint, "/")
	if (S3AccessKeyID == "") != (S3SecretAccessKey == "") {
		slog.Error("MEDIA_S3_ACCESS_KEY_ID and MEDIA_S3_SECRET_ACCESS_KEY must be set together")
		os.Exit(1)
	}

	LiveKitURL = strings.TrimSuffix(LiveKitURL, "/")
	set := 0
	for _, v := range []string{LiveKitURL, LiveKitAPIKey, LiveKitAPISecret} {
		if v != "" {
			set++
		}
	}
	switch {
	case set == 0:
		slog.Info("LIVEKIT_URL is not set, live video is off")
	case set != 3:
		slog.Error("LIVEKIT_URL, LIVEKIT_API_KEY and LIVEKIT_API_SECRET must be set together")
		os.Exit(1)
	case len(LiveKitAPISecret) < 32:
		slog.Error("LIVEKIT_API_SECRET must be at least 32 characters")
		os.Exit(1)
	}

	positiveDuration("MEDIA_CACHE_TTL", &CacheTTL)
	positiveDuration("MEDIA_VIDEO_IDLE_TIMEOUT", &VideoIdleTimeout)
	positiveDuration("MEDIA_VIDEO_SWEEP_INTERVAL", &VideoSweepInterval)
}

func positiveDuration(name string, target *time.Duration) {
	v := os.Getenv(name)
	if v == "" {
		return
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		slog.Error(name+" must be a positive duration", "value", v)
		os.Exit(1)
	}
	*target = d
}

func serviceURL(name, value, fallback string) string {
	value = strings.TrimSuffix(value, "/")
	if value == "" {
		slog.Info(name + " is not set, defaulting to " + fallback)
		return fallback
	}
	return value
}
