package config

import (
	"fmt"
	"os"
	"strings"
)

type ServiceInfo struct {
	Name    string
	Version string
}

func (s ServiceInfo) FormattedNameWithVersion() string {
	return fmt.Sprintf("%s v%s", s.Name, s.Version)
}

func (s ServiceInfo) PathPrefix() string {
	return strings.ToLower(s.Name)
}

var Service = ServiceInfo{
	Name:    "Auth",
	Version: "4.0.0",
}

var Env = os.Getenv("ENV")
var Port = os.Getenv("PORT")

var DatabaseURL = os.Getenv("DATABASE_URL")

// SigningKey is a base64 Ed25519 seed, e.g. `openssl rand -base64 32`.
var SigningKey = os.Getenv("AUTH_SIGNING_KEY")

// Issuer is the iss claim on access tokens, shared by auth and every verifier.
var Issuer = os.Getenv("AUTH_ISSUER")

// NotifyServiceURL is Notify's API, which sends verification emails.
var NotifyServiceURL = os.Getenv("NOTIFY_SERVICE_URL")

// NotifyToken is a Sentinel service account token whose application has a
// Notify policy allowing EMAIL to addresses. Without it, outside production,
// verification codes are logged instead of sent.
var NotifyToken = os.Getenv("NOTIFY_TOKEN")

// NotifyEmailSenderID picks a Notify email sender; empty uses Notify's default.
var NotifyEmailSenderID = os.Getenv("NOTIFY_EMAIL_SENDER_ID")

// SchemaVersion is the Postgres migration this build needs.
const SchemaVersion = 8

func IsProduction() bool {
	return Env == "PROD"
}
