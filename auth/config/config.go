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

// SchemaVersion is the Postgres migration this build needs.
const SchemaVersion = 2

func IsProduction() bool {
	return Env == "PROD"
}
