package config

import (
	"fmt"
	"os"
)

type ServiceInfo struct {
	Name    string
	Version string
}

func (s ServiceInfo) FormattedNameWithVersion() string {
	return fmt.Sprintf("%s v%s", s.Name, s.Version)
}

var Service = ServiceInfo{
	Name:    "Admin",
	Version: "4.0.0",
}

var Env = os.Getenv("ENV")
var Port = os.Getenv("PORT")

var DatabaseURL = os.Getenv("DATABASE_URL")

// ClickHouseURL is optional; without it the ClickHouse pages report it as not configured.
var ClickHouseURL = os.Getenv("CLICKHOUSE_URL")

// ClickHouseCA is a PEM CA the ClickHouse server certificate must chain to.
var ClickHouseCA = os.Getenv("CLICKHOUSE_CA")

// ValkeyURL is optional; without it rate limit usage is not shown.
var ValkeyURL = os.Getenv("VALKEY_URL")

// AuthServiceURL is where the token inspector fetches the auth service's JWKS.
var AuthServiceURL = os.Getenv("AUTH_SERVICE_URL")

// BasePath is the prefix a gateway serves this app under (e.g. "/admin").
// Routes are always registered at the root; only generated links use it.
var BasePath = os.Getenv("BASE_PATH")

// Issuer is the iss claim on access tokens, shared by auth and every verifier.
var Issuer = os.Getenv("AUTH_ISSUER")

// URL is admin's public address (e.g. "https://admin.mapache.racing"), used
// for the Google redirect URI and to mark cookies Secure.
var URL = os.Getenv("ADMIN_URL")

var GoogleClientID = os.Getenv("ADMIN_GOOGLE_CLIENT_ID")
var GoogleClientSecret = os.Getenv("ADMIN_GOOGLE_CLIENT_SECRET")

// BootstrapEmails may always sign in, so admin is reachable before anyone is
// added to the allowlist or before its migration has run.
var BootstrapEmails []string

// DevAdminEmail is who every request acts as when sign-in is off in dev.
const DevAdminEmail = "admin@mapache-development.racing"

// SignInEnabled is false only in dev without Google credentials.
func SignInEnabled() bool {
	return GoogleClientID != ""
}

// SchemaVersion is the Postgres migration this build needs.
const SchemaVersion = 17

// ClickHouseSchemaVersion is the ClickHouse migration this build needs.
const ClickHouseSchemaVersion = 2

func IsProduction() bool {
	return Env == "PROD"
}
