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
	Name:    "Sessions",
	Version: "4.0.0",
}

var Env = os.Getenv("ENV")
var Port = os.Getenv("PORT")
var DatabaseURL = os.Getenv("DATABASE_URL")

// KafkaBrokers is Kafka's internal listener, which carries every job this
// service runs. KafkaPassword is the SASL/PLAIN password of the sessions
// user there.
var KafkaBrokers = os.Getenv("SESSIONS_KAFKA_BROKERS")
var KafkaPassword = os.Getenv("SESSIONS_KAFKA_PASSWORD")

const KafkaUsername = "sessions"

// AuthServiceURL is where sessions fetches the JWKS.
var AuthServiceURL = os.Getenv("AUTH_SERVICE_URL")

// CoreServiceURL is where sessions checks membership and looks up vehicles.
var CoreServiceURL = os.Getenv("CORE_SERVICE_URL")

// SignalsServiceURL is where sessions reads the data it detects sessions in.
var SignalsServiceURL = os.Getenv("SIGNALS_SERVICE_URL")

// Issuer is the iss claim on access tokens, shared by auth and every verifier.
var Issuer = os.Getenv("AUTH_ISSUER")

var CacheTTL = 30 * time.Second

// SchemaVersion is the Postgres migration this build needs.
const SchemaVersion = 16

// Bucket is the resolution inference reads data at. ReadWindow keeps each
// read under the signals service's internal limit.
const (
	Bucket     = time.Second
	ReadWindow = 5 * 24 * time.Hour
)

// MaxStatsSpan bounds the sessions whose distance and top speed are worked
// out when someone edits them; longer ones are left without.
const MaxStatsSpan = 5 * 24 * time.Hour

const MaxSessionsPerPage = 100

func IsProduction() bool {
	return Env == "PROD"
}
