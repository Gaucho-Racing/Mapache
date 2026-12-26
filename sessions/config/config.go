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

// SchemaVersion is the Postgres migration this build needs.
const SchemaVersion = 14

func IsProduction() bool {
	return Env == "PROD"
}
