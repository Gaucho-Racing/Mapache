// Package ratelimit is the registry of every rate limit Mapache enforces, with
// its default. Organizations can override any of them; services enforce the
// effective value core hands them.
package ratelimit

import (
	"errors"
	"fmt"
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

// Limit keys are namespaced by service and path, so realtime ingest over MQTT
// can get limits of its own.
const (
	IngestHTTPKeyRequests          = "ingest.http.key.requests"
	IngestHTTPKeyReadings          = "ingest.http.key.readings"
	IngestHTTPKeyConcurrentUploads = "ingest.http.key.concurrent_uploads"
	IngestHTTPOrgReadings          = "ingest.http.org.readings"
)

var Catalog = []Limit{
	{
		Key: IngestHTTPKeyRequests, Name: "HTTP uploads per key", Scope: ScopeKey, Kind: KindRate, Unit: "uploads",
		Description: "Signal upload requests one key may send.",
		Default:     Value{PerMinute: 30, Burst: 10},
	},
	{
		Key: IngestHTTPKeyReadings, Name: "HTTP readings per key", Scope: ScopeKey, Kind: KindRate, Unit: "readings",
		Description: "Readings one key may upload. An upload larger than the burst is refused outright.",
		Default:     Value{PerMinute: 20_000_000, Burst: 40_000_000},
	},
	{
		Key: IngestHTTPKeyConcurrentUploads, Name: "Concurrent HTTP uploads per key", Scope: ScopeKey, Kind: KindConcurrency, Unit: "uploads",
		Description: "Uploads one key may have in progress at the same time.",
		Default:     Value{Burst: 2},
	},
	{
		Key: IngestHTTPOrgReadings, Name: "HTTP readings per organization", Scope: ScopeOrg, Kind: KindRate, Unit: "readings",
		Description: "Readings all of an organization's keys may upload over HTTP together.",
		Default:     Value{PerMinute: 100_000_000, Burst: 200_000_000},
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
