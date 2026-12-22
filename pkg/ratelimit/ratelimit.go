// Package ratelimit is the registry of every rate limit Mapache enforces, with
// its default. Organizations can override any of them; services enforce the
// effective value core hands them.
package ratelimit

import (
	"errors"
	"fmt"
	"time"
)

type Scope string

const (
	// ScopeKey limits each API key on its own.
	ScopeKey Scope = "key"
	// ScopeOrg limits everything an organization does, summed across its keys.
	ScopeOrg Scope = "org"
)

type Kind string

const (
	// KindRate is a token bucket: Burst tokens, refilled at PerMinute.
	KindRate Kind = "rate"
	// KindConcurrency caps how many operations run at once at Burst.
	KindConcurrency Kind = "concurrency"
)

type Value struct {
	PerMinute int64 `json:"per_minute,omitempty"`
	Burst     int64 `json:"burst"`
}

type Limit struct {
	Key         string
	Name        string
	Description string
	Scope       Scope
	Kind        Kind
	Unit        string
	Default     Value
}

// Limit keys are namespaced by service and path, so each ingest path gets
// limits of its own.
const (
	IngestHTTPKeyRequestCount      = "ingest.http.key.request_count"
	IngestHTTPKeySignalCount       = "ingest.http.key.signal_count"
	IngestHTTPKeyConcurrentUploads = "ingest.http.key.concurrent_uploads"
	IngestHTTPOrgSignalCount       = "ingest.http.org.signal_count"
	IngestMQTTKeyMessageCount      = "ingest.mqtt.key.message_count"
	IngestMQTTKeySignalCount       = "ingest.mqtt.key.signal_count"
	IngestMQTTOrgSignalCount       = "ingest.mqtt.org.signal_count"
	IngestKafkaKeyMessageCount     = "ingest.kafka.key.message_count"
	IngestKafkaKeySignalCount      = "ingest.kafka.key.signal_count"
	IngestKafkaOrgSignalCount      = "ingest.kafka.org.signal_count"
)

var Catalog = []Limit{
	{
		Key: IngestHTTPKeyRequestCount, Name: "HTTP requests per key", Scope: ScopeKey, Kind: KindRate, Unit: "requests",
		Description: "Upload requests one key may send, however many signals each carries.",
		Default:     Value{PerMinute: 30, Burst: 10},
	},
	{
		Key: IngestHTTPKeySignalCount, Name: "HTTP signals per key", Scope: ScopeKey, Kind: KindRate, Unit: "signals",
		Description: "Signals one key may upload, counted across all its requests. An upload with more signals than the burst is refused outright.",
		Default:     Value{PerMinute: 20_000_000, Burst: 40_000_000},
	},
	{
		Key: IngestHTTPKeyConcurrentUploads, Name: "Concurrent HTTP uploads per key", Scope: ScopeKey, Kind: KindConcurrency, Unit: "uploads",
		Description: "Uploads one key may have in progress at the same time.",
		Default:     Value{Burst: 2},
	},
	{
		Key: IngestHTTPOrgSignalCount, Name: "HTTP signals per organization", Scope: ScopeOrg, Kind: KindRate, Unit: "signals",
		Description: "Signals all of an organization's keys may upload over HTTP together.",
		Default:     Value{PerMinute: 100_000_000, Burst: 200_000_000},
	},
	{
		Key: IngestMQTTKeyMessageCount, Name: "MQTT messages per key", Scope: ScopeKey, Kind: KindRate, Unit: "messages",
		Description: "Messages one key may publish, however many signals each carries.",
		Default:     Value{PerMinute: 12_000, Burst: 2_000},
	},
	{
		Key: IngestMQTTKeySignalCount, Name: "MQTT signals per key", Scope: ScopeKey, Kind: KindRate, Unit: "signals",
		Description: "Signals one key may publish, counted across all its messages.",
		Default:     Value{PerMinute: 6_000_000, Burst: 1_000_000},
	},
	{
		Key: IngestMQTTOrgSignalCount, Name: "MQTT signals per organization", Scope: ScopeOrg, Kind: KindRate, Unit: "signals",
		Description: "Signals all of an organization's keys may publish over MQTT together.",
		Default:     Value{PerMinute: 30_000_000, Burst: 5_000_000},
	},
	{
		Key: IngestKafkaKeyMessageCount, Name: "Kafka records per key", Scope: ScopeKey, Kind: KindRate, Unit: "records",
		Description: "Records one key may produce, however many signals each carries.",
		Default:     Value{PerMinute: 12_000, Burst: 2_000},
	},
	{
		Key: IngestKafkaKeySignalCount, Name: "Kafka signals per key", Scope: ScopeKey, Kind: KindRate, Unit: "signals",
		Description: "Signals one key may produce, counted across all its records.",
		Default:     Value{PerMinute: 6_000_000, Burst: 1_000_000},
	},
	{
		Key: IngestKafkaOrgSignalCount, Name: "Kafka signals per organization", Scope: ScopeOrg, Kind: KindRate, Unit: "signals",
		Description: "Signals all of an organization's keys may produce over Kafka together.",
		Default:     Value{PerMinute: 30_000_000, Burst: 5_000_000},
	},
}

func Lookup(key string) (Limit, bool) {
	for _, l := range Catalog {
		if l.Key == key {
			return l, true
		}
	}
	return Limit{}, false
}

var ErrInvalidValue = errors.New("invalid rate limit")

func (l Limit) Validate(v Value) error {
	if v.Burst <= 0 {
		return fmt.Errorf("%w: %s must be a positive number", ErrInvalidValue, l.BurstLabel())
	}
	switch l.Kind {
	case KindRate:
		if v.PerMinute <= 0 {
			return fmt.Errorf("%w: per minute must be a positive number", ErrInvalidValue)
		}
	case KindConcurrency:
		if v.PerMinute != 0 {
			return fmt.Errorf("%w: %s has no per-minute rate", ErrInvalidValue, l.Name)
		}
	}
	return nil
}

func (l Limit) BurstLabel() string {
	if l.Kind == KindConcurrency {
		return "max at once"
	}
	return "burst"
}

// Effective applies overrides to the defaults. Overrides for limits no longer
// in the catalog are ignored.
func Effective(overrides map[string]Value) map[string]Value {
	out := make(map[string]Value, len(Catalog))
	for _, l := range Catalog {
		out[l.Key] = l.Default
		if v, ok := overrides[l.Key]; ok {
			out[l.Key] = v
		}
	}
	return out
}

// StaleSlot is how long a concurrency slot survives a service instance that
// died before releasing it.
const StaleSlot = 30 * time.Minute

// StateKey is where a limit's state lives in Valkey. It hashes on the
// organization, so every bucket one operation touches lands in the same slot
// if Valkey is ever clustered.
func StateKey(l Limit, orgID, keyID string) string {
	k := "ratelimit:{" + orgID + "}:" + l.Key
	if l.Scope == ScopeKey {
		k += ":" + keyID
	}
	return k
}

// Level is how many tokens a bucket holds at now (Unix milliseconds), given
// the state ingest last stored. A bucket with no state is full.
func Level(v Value, tokens float64, updatedMs, nowMs int64, hasState bool) float64 {
	if !hasState {
		return float64(v.Burst)
	}
	refill := float64(max(0, nowMs-updatedMs)) * float64(v.PerMinute) / 60000
	return min(float64(v.Burst), tokens+refill)
}
