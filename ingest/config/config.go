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
	Name:    "Ingest",
	Version: "4.0.0",
}

var Env = os.Getenv("ENV")
var Port = os.Getenv("PORT")

var ClickHouseURL = os.Getenv("CLICKHOUSE_URL")

// ClickHouseCA is a PEM CA the ClickHouse server certificate must chain to.
var ClickHouseCA = os.Getenv("CLICKHOUSE_CA")

// ValkeyURL holds rate limit state shared by every ingest replica.
var ValkeyURL = os.Getenv("VALKEY_URL")

// AuthServiceURL is where ingest fetches the JWKS and introspects raw API keys.
var AuthServiceURL = os.Getenv("AUTH_SERVICE_URL")

// CoreServiceURL is where ingest resolves an upload key to its vehicle.
var CoreServiceURL = os.Getenv("CORE_SERVICE_URL")

// Issuer is the iss claim on access tokens, shared by auth and every verifier.
var Issuer = os.Getenv("AUTH_ISSUER")

// MQTTURL is EMQX's internal listener. Ingest consumes MQTT only when it is set.
var MQTTURL = os.Getenv("INGEST_MQTT_URL")

// MQTTPassword is what ingest's own subscriber presents to EMQX. Ingest also
// answers EMQX's auth hook, so the secret never leaves ingest's own config.
var MQTTPassword = os.Getenv("INGEST_MQTT_PASSWORD")

const (
	MQTTUsername       = "ingest"
	MQTTClientIDPrefix = "ingest-"
	MQTTShareGroup     = "ingest"
	MQTTSessionExpiry  = 30
	MQTTMaxSignals     = 100_000
	MQTTFlushInterval  = 250 * time.Millisecond
	MQTTFlushSignals   = 100_000
	MQTTFlushMessages  = 5_000
	MQTTReceiveMaximum = 10_000
)

// KafkaBrokers lists Kafka's internal listener (host:port, comma separated).
// Ingest consumes Kafka only when it is set.
var KafkaBrokers = os.Getenv("INGEST_KAFKA_BROKERS")

// KafkaPassword is what ingest presents on Kafka's internal listener, where
// it is the superuser that provisions topics and ACLs for keys.
var KafkaPassword = os.Getenv("INGEST_KAFKA_PASSWORD")

const (
	KafkaUsername         = "ingest"
	KafkaGroup            = "ingest"
	KafkaMaxSignals       = 100_000
	KafkaFlushInterval    = 250 * time.Millisecond
	KafkaFlushSignals     = 100_000
	KafkaFlushRecords     = 5_000
	KafkaMetadataMaxAge   = 5 * time.Second
	KafkaSignalsRetention = 7 * 24 * time.Hour
	KafkaErrorsRetention  = time.Hour
)

// ClickHouseSchemaVersion is the ClickHouse migration this build needs.
const ClickHouseSchemaVersion = 3

const (
	MaxBodyBytes        = 64 << 20
	MaxDecodedBytes     = 512 << 20
	MaxSignalsPerUpload = 2_000_000
	MaxFramesPerUpload  = 1_000_000
	InsertBlockSize     = 100_000
)

// ActivityFlushInterval is how often each replica writes what the ingest page
// shows, so it is also how far behind that page can be.
var ActivityFlushInterval = 10 * time.Second

// SessionsFlushInterval is how often each replica asks for the sessions of
// vehicles that received readings to be detected again. It needs Kafka.
var SessionsFlushInterval = 30 * time.Second

const (
	ProblemsPerKeyMinute = 20
	MaxBufferedProblems  = 10_000
	ErrorsPerProblem     = 10
	MaxProblemsPerPage   = 200
)

var (
	CacheTTL = 30 * time.Second
	// MaxConcurrentUploads bounds the memory of one instance, so unlike the
	// per-key and per-org limits it is not shared through Valkey.
	MaxConcurrentUploads = 16
)

func IsProduction() bool {
	return Env == "PROD"
}
