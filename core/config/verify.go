package config

import (
	"log/slog"
	"net/url"
	"os"
	"strings"

	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gaucho-racing/mapache/pkg/logger"
)

func Verify() {
	if Env == "" {
		Env = "PROD"
	}
	slog.SetDefault(logger.New("core", IsProduction()))
	if Issuer == "" {
		if IsProduction() {
			slog.Error("AUTH_ISSUER is required when ENV=PROD")
			os.Exit(1)
		}
		Issuer = authtoken.DevIssuer
		slog.Info("AUTH_ISSUER is not set, defaulting to " + Issuer)
	}
	issuer, err := url.Parse(Issuer)
	if err != nil || issuer.Hostname() == "" {
		slog.Error("AUTH_ISSUER must be a URL with a host", "issuer", Issuer)
		os.Exit(1)
	}
	DeviceEmailDomain = "devices." + issuer.Hostname()
	WebURL = strings.TrimSuffix(WebURL, "/")
	if WebURL == "" {
		WebURL = strings.TrimSuffix(Issuer, "/")
	}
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
	IngestServiceURL = strings.TrimSuffix(IngestServiceURL, "/")
	if IngestServiceURL == "" {
		IngestServiceURL = "http://localhost:8083"
		slog.Info("INGEST_SERVICE_URL is not set, defaulting to " + IngestServiceURL)
	}
	NotifyServiceURL = strings.TrimSuffix(NotifyServiceURL, "/")
	if NotifyServiceURL == "" {
		NotifyServiceURL = "https://notify.gauchoracing.com/api"
		slog.Info("NOTIFY_SERVICE_URL is not set, defaulting to " + NotifyServiceURL)
	}
	if NotifyToken == "" {
		slog.Warn("NOTIFY_TOKEN is not set, invites will not be emailed")
	}
	DepotServiceURL = strings.TrimSuffix(DepotServiceURL, "/")
	if DepotServiceURL == "" {
		DepotServiceURL = "https://depot.gauchoracing.com/api"
		slog.Info("DEPOT_SERVICE_URL is not set, defaulting to " + DepotServiceURL)
	}
	if DepotBucket == "" && !IsProduction() {
		DepotBucket = "gaucho-racing-development"
	}
	if DepotToken == "" || DepotBucket == "" {
		slog.Warn("DEPOT_TOKEN or DEPOT_BUCKET is not set, image uploads are disabled")
	}
}
