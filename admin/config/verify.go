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
	verifySignIn()
	if ClickHouseURL == "" {
		slog.Info("CLICKHOUSE_URL is not set, ClickHouse pages are disabled")
	}
	if ValkeyURL == "" {
		slog.Info("VALKEY_URL is not set, rate limit usage is hidden")
	}
}

func verifySignIn() {
	for _, email := range strings.Split(os.Getenv("ADMIN_BOOTSTRAP_EMAILS"), ",") {
		if email = strings.ToLower(strings.TrimSpace(email)); email != "" {
			BootstrapEmails = append(BootstrapEmails, email)
		}
	}
	URL = strings.TrimSuffix(URL, "/")
	if GoogleClientID == "" && GoogleClientSecret == "" {
		if IsProduction() {
			slog.Error("ADMIN_GOOGLE_CLIENT_ID and ADMIN_GOOGLE_CLIENT_SECRET are required when ENV=PROD")
			os.Exit(1)
		}
		slog.Warn("Google sign-in is not configured, every request acts as " + DevAdminEmail)
		return
	}
	if GoogleClientID == "" || GoogleClientSecret == "" || URL == "" {
		slog.Error("Google sign-in needs ADMIN_GOOGLE_CLIENT_ID, ADMIN_GOOGLE_CLIENT_SECRET and ADMIN_URL")
		os.Exit(1)
	}
	if len(BootstrapEmails) == 0 {
		slog.Warn("ADMIN_BOOTSTRAP_EMAILS is not set, only admins in the allowlist can sign in")
	}
}
