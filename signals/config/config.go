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

func IsProduction() bool {
	return Env == "PROD"
}
