package config

import (
	"fmt"
	"os"
	"strings"
	"time"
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
	Name:    "Query",
	Version: "4.0.0",
}

var Env = os.Getenv("ENV")
var Port = os.Getenv("PORT")

var ClickHouseURL = os.Getenv("CLICKHOUSE_URL")

// ClickHouseCA is a PEM CA the ClickHouse server certificate must chain to.
var ClickHouseCA = os.Getenv("CLICKHOUSE_CA")

// ValkeyURL is where ingest publishes readings as it accepts them.
var ValkeyURL = os.Getenv("VALKEY_URL")

// AuthServiceURL is where query fetches the JWKS.
var AuthServiceURL = os.Getenv("AUTH_SERVICE_URL")

// CoreServiceURL is where query checks membership.
var CoreServiceURL = os.Getenv("CORE_SERVICE_URL")

// SignalsServiceURL is where query reads each vehicle's universal signal
// mappings.
var SignalsServiceURL = os.Getenv("SIGNALS_SERVICE_URL")

// Issuer is the iss claim on access tokens, shared by auth and every verifier.
var Issuer = os.Getenv("AUTH_ISSUER")

var CacheTTL = 30 * time.Second

// LiveTick is how often a live query sends what changed. It bounds the
// latency the engine adds on top of ingest.
var LiveTick = 50 * time.Millisecond

// ClickHouseSchemaVersion is the ClickHouse migration this build needs.
const ClickHouseSchemaVersion = 1

const (
	// DefaultPoints is how many buckets a query gets when it names no interval.
	DefaultPoints = 600
	// MaxPoints bounds the buckets of one query.
	MaxPoints = 20_000
	// MaxInternalPoints bounds the buckets of one read by another service,
	// which reads long ranges at once.
	MaxInternalPoints = 600_000
	// MaxRefs bounds the signal references in one request.
	MaxRefs = 32
	// MaxLiveWindow is the longest range a live query may keep in memory.
	MaxLiveWindow = 6 * time.Hour
	// MaxSQLRows bounds what one SQL query returns.
	MaxSQLRows = 10_000
	// MaxSQLDuration is how long one SQL query may run.
	MaxSQLDuration = 30 * time.Second
	// MaxSQLRowsRead bounds how much one SQL query may scan.
	MaxSQLRowsRead = 2_000_000_000
)

func IsProduction() bool {
	return Env == "PROD"
}
