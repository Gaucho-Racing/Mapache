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
	Name:    "Signals",
	Version: "4.0.0",
}

var Env = os.Getenv("ENV")
var Port = os.Getenv("PORT")
var DatabaseURL = os.Getenv("DATABASE_URL")

var ClickHouseURL = os.Getenv("CLICKHOUSE_URL")

// ClickHouseCA is a PEM CA the ClickHouse server certificate must chain to.
var ClickHouseCA = os.Getenv("CLICKHOUSE_CA")

// AuthServiceURL is where signals fetches the JWKS.
var AuthServiceURL = os.Getenv("AUTH_SERVICE_URL")

// CoreServiceURL is where signals checks membership and looks up vehicles.
var CoreServiceURL = os.Getenv("CORE_SERVICE_URL")

// Issuer is the iss claim on access tokens, shared by auth and every verifier.
var Issuer = os.Getenv("AUTH_ISSUER")

var CacheTTL = 30 * time.Second

// KafkaBrokers is Kafka's internal listener, where signals enqueues jobs
// such as detecting sessions again after a mapping changes. KafkaPassword is
// the SASL/PLAIN password of the signals user there.
var KafkaBrokers = os.Getenv("SIGNALS_KAFKA_BROKERS")
var KafkaPassword = os.Getenv("SIGNALS_KAFKA_PASSWORD")

const KafkaUsername = "signals"

// SchemaVersion is the Postgres migration this build needs.
const SchemaVersion = 15

// ClickHouseSchemaVersion is the ClickHouse migration this build needs.
const ClickHouseSchemaVersion = 1

// MaxPoints bounds one series in one response, so a wide range must use a
// wider bucket.
const MaxPoints = 20_000

// MaxInternalPoints is the same bound for other services, which read long
// ranges at fine buckets and page through history in windows under it.
const MaxInternalPoints = 600_000

func IsProduction() bool {
	return Env == "PROD"
}
