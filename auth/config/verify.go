package config

import (
	"log/slog"
	"os"

	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gaucho-racing/mapache/pkg/logger"
)

func Verify() {
	if Env == "" {
		Env = "PROD"
	}
	slog.SetDefault(logger.New("auth", IsProduction()))
	if Issuer == "" {
		if IsProduction() {
			slog.Error("AUTH_ISSUER is required when ENV=PROD")
			os.Exit(1)
		}
		Issuer = authtoken.DevIssuer
		slog.Info("AUTH_ISSUER is not set, defaulting to " + Issuer)
	}
	if Port == "" {
		Port = "8080"
		slog.Info("PORT is not set, defaulting to " + Port)
	}
	if DatabaseURL == "" {
		DatabaseURL = "postgres://mapache:mapache@localhost:5432/mapache?sslmode=disable"
		slog.Info("DATABASE_URL is not set, defaulting to local postgres")
	}
	if SigningKey == "" && IsProduction() {
		slog.Error("AUTH_SIGNING_KEY is required when ENV=PROD")
		os.Exit(1)
	}
	if NotifyServiceURL == "" {
		NotifyServiceURL = "https://notify.gauchoracing.com/api"
		slog.Info("NOTIFY_SERVICE_URL is not set, defaulting to " + NotifyServiceURL)
	}
	if NotifyToken == "" {
		if IsProduction() {
			slog.Error("NOTIFY_TOKEN is required when ENV=PROD")
			os.Exit(1)
		}
		slog.Warn("NOTIFY_TOKEN is not set, verification codes will be logged instead of emailed")
	}
}
