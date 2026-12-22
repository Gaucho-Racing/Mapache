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
	Name:    "Core",
	Version: "4.0.0",
}

var Env = os.Getenv("ENV")
var Port = os.Getenv("PORT")

var DatabaseURL = os.Getenv("DATABASE_URL")

// AuthServiceURL is where core fetches the JWKS it verifies access tokens with.
var AuthServiceURL = os.Getenv("AUTH_SERVICE_URL")

// IngestServiceURL is where core asks ingest to create and delete a key's
// Kafka topics.
var IngestServiceURL = os.Getenv("INGEST_SERVICE_URL")

// Issuer is the iss claim on access tokens, shared by auth and every verifier.
var Issuer = os.Getenv("AUTH_ISSUER")

// DeviceEmailDomain gives device entities a synthetic email on the issuer's host.
var DeviceEmailDomain string

// SchemaVersion is the Postgres migration this build needs.
const SchemaVersion = 7

func IsProduction() bool {
	return Env == "PROD"
}
