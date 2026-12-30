package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"time"

	"github.com/gaucho-racing/mapache/pkg/dbc"
)

// maxDecoders bounds the parsed versions one replica keeps. Versions never
// change, so dropping them all when it fills is only a cache miss.
const maxDecoders = 256

// Timeline is a vehicle's CAN Database versions per bus number, oldest first.
type Timeline map[uint8][]Schema

// Schema is one version, in effect from From (Unix microseconds) until the
// next one's. Decoder is nil when the version could not be parsed.
type Schema struct {
	From      int64
	VersionID string
	Decoder   *dbc.Decoder
}

// At is the version in effect on bus at ts, or nil before the first one.
func (t Timeline) At(bus uint8, ts int64) *Schema {
	schemas := t[bus]
	i := sort.Search(len(schemas), func(i int) bool { return schemas[i].From > ts })
	if i == 0 {
		return nil
	}
	return &schemas[i-1]
}

// CANSchemas asks core which CAN Database versions each vehicle decodes
// frames with, caching each vehicle's timeline for the TTL and each parsed
// version for as long as the replica runs.
type CANSchemas struct {
	coreURL string
	ttl     time.Duration
	client  *http.Client

	mu        sync.Mutex
	timelines map[string]cachedTimeline
	decoders  map[string]*dbc.Decoder
}

type cachedTimeline struct {
	timeline Timeline
	expires  time.Time
}

func NewCANSchemas(coreURL string, ttl time.Duration) *CANSchemas {
	return &CANSchemas{
		coreURL:   coreURL,
		ttl:       ttl,
		client:    &http.Client{Timeout: 10 * time.Second},
		timelines: map[string]cachedTimeline{},
		decoders:  map[string]*dbc.Decoder{},
	}
}

func (s *CANSchemas) Timeline(ctx context.Context, orgID, vehicleID string) (Timeline, error) {
	key := orgID + "/" + vehicleID
	s.mu.Lock()
	cached, ok := s.timelines[key]
	s.mu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		return cached.timeline, nil
	}

	var entries []struct {
		Bus           uint8     `json:"bus"`
		VersionID     string    `json:"version_id"`
		EffectiveFrom time.Time `json:"effective_from"`
	}
	target := s.coreURL + "/internal/orgs/" + url.PathEscape(orgID) + "/vehicles/" + url.PathEscape(vehicleID) + "/can-schemas"
	found, err := s.get(ctx, target, &entries)
	if err != nil {
		return nil, err
	}
	timeline := Timeline{}
	if found {
		for _, e := range entries {
			decoder, err := s.decoder(ctx, orgID, e.VersionID)
			if err != nil {
				return nil, err
			}
			timeline[e.Bus] = append(timeline[e.Bus], Schema{From: e.EffectiveFrom.UnixMicro(), VersionID: e.VersionID, Decoder: decoder})
		}
	}

	s.mu.Lock()
	if len(s.timelines) > 10_000 {
		clear(s.timelines)
	}
	s.timelines[key] = cachedTimeline{timeline: timeline, expires: time.Now().Add(s.ttl)}
	s.mu.Unlock()
	return timeline, nil
}

func (s *CANSchemas) decoder(ctx context.Context, orgID, versionID string) (*dbc.Decoder, error) {
	s.mu.Lock()
	d, ok := s.decoders[versionID]
	s.mu.Unlock()
	if ok {
		return d, nil
	}

	var body struct {
		Source []byte `json:"source"`
	}
	target := s.coreURL + "/internal/orgs/" + url.PathEscape(orgID) + "/can-versions/" + url.PathEscape(versionID) + "/source"
	found, err := s.get(ctx, target, &body)
	if err != nil {
		return nil, err
	}
	if found {
		if parsed, err := dbc.Parse(body.Source); err != nil {
			slog.Error("parse can version; its frames are stored undecoded", "version_id", versionID, "error", err)
		} else {
			d = dbc.NewDecoder(parsed)
		}
	}

	s.mu.Lock()
	if len(s.decoders) >= maxDecoders {
		clear(s.decoders)
	}
	s.decoders[versionID] = d
	s.mu.Unlock()
	return d, nil
}

func (s *CANSchemas) get(ctx context.Context, target string, out any) (found bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return false, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return false, fmt.Errorf("%w: decode %s: %v", ErrUnavailable, target, err)
		}
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("%w: core answered %d", ErrUnavailable, resp.StatusCode)
}

// TimelineWaiting waits out core being unavailable rather than failing, so a
// broker consumer holds the message back instead of storing it undecoded.
func TimelineWaiting(ctx context.Context, s *CANSchemas, up *Uploader) (Timeline, error) {
	for attempt := 0; ; attempt++ {
		t, err := s.Timeline(ctx, up.OrgID, up.VehicleID)
		if !errors.Is(err, ErrUnavailable) {
			return t, err
		}
		slog.Error("load can schemas, retrying", "vehicle_id", up.VehicleID, "error", err)
		if err := Sleep(ctx, Backoff(attempt)); err != nil {
			return nil, err
		}
	}
}
