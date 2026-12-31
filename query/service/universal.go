package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/gaucho-racing/mapache/pkg/signal"
	"github.com/gaucho-racing/mapache/query/config"
)

// Source is the stored signal a name reads and how its values are mapped.
type Source struct {
	Name   string  `json:"source"`
	Scale  float64 `json:"scale"`
	Offset float64 `json:"offset"`
}

func (s Source) identity() bool { return s.Scale == 1 && s.Offset == 0 }

func (s Source) apply(v float64) float64 { return v*s.Scale + s.Offset }

// valueSQL is value with the mapping applied, for aggregating in ClickHouse.
func (s Source) valueSQL() string {
	if s.identity() {
		return "value"
	}
	return fmt.Sprintf("(value * %s + %s)", strconv.FormatFloat(s.Scale, 'g', -1, 64), strconv.FormatFloat(s.Offset, 'g', -1, 64))
}

// Sources maps each name a request reads to the stored signal behind it.
type Sources map[string]Source

func (s Sources) of(name string) Source {
	if src, ok := s[name]; ok {
		return src
	}
	return Source{Name: name, Scale: 1}
}

// Resolve maps names for one vehicle. Universal names follow the vehicle's
// mappings; any other name reads itself unchanged.
func Resolve(ctx context.Context, orgID, vehicleID string, names []string) (Sources, error) {
	return resolve(ctx, orgID, vehicleID, names, false)
}

// resolve skips the cache when fresh, for reads that follow a mapping change.
func resolve(ctx context.Context, orgID, vehicleID string, names []string, fresh bool) (Sources, error) {
	out := make(Sources, len(names))
	var mapped map[string]Source
	for _, n := range names {
		if !signal.IsUniversal(n) {
			out[n] = Source{Name: n, Scale: 1}
			continue
		}
		if _, ok := signal.LookupUniversal(n); !ok {
			return nil, invalid("%s is not a universal signal", n)
		}
		if mapped == nil {
			var err error
			if mapped, err = mappings.get(ctx, orgID, vehicleID, fresh); err != nil {
				return nil, err
			}
		}
		src, ok := mapped[n]
		if !ok {
			return nil, invalid("%s is not a universal signal", n)
		}
		out[n] = src
	}
	return out, nil
}

// UniversalNames is every universal signal, for editors to complete.
func UniversalNames() []string {
	out := make([]string, len(signal.UniversalCatalog))
	for i, u := range signal.UniversalCatalog {
		out[i] = u.Name
	}
	return out
}

var mappings = &mappingCache{
	client:  &http.Client{Timeout: 5 * time.Second},
	entries: map[string]mappingEntry{},
}

type mappingCache struct {
	client  *http.Client
	mu      sync.Mutex
	entries map[string]mappingEntry
}

type mappingEntry struct {
	sources map[string]Source
	expires time.Time
}

func (c *mappingCache) get(ctx context.Context, orgID, vehicleID string, fresh bool) (map[string]Source, error) {
	key := orgID + "/" + vehicleID
	c.mu.Lock()
	e, ok := c.entries[key]
	c.mu.Unlock()
	if ok && !fresh && time.Now().Before(e.expires) {
		return e.sources, nil
	}
	sources, err := c.fetch(ctx, orgID, vehicleID)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.entries[key] = mappingEntry{sources: sources, expires: time.Now().Add(config.CacheTTL)}
	c.mu.Unlock()
	return sources, nil
}

func (c *mappingCache) fetch(ctx context.Context, orgID, vehicleID string) (map[string]Source, error) {
	target := config.SignalsServiceURL + "/internal/orgs/" + url.PathEscape(orgID) + "/vehicles/" + url.PathEscape(vehicleID) + "/universal"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("read universal mappings: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("read universal mappings: signals answered %d", resp.StatusCode)
	}
	var views []struct {
		Name string `json:"name"`
		Source
	}
	if err := json.NewDecoder(resp.Body).Decode(&views); err != nil {
		return nil, fmt.Errorf("decode universal mappings: %w", err)
	}
	out := make(map[string]Source, len(views))
	for _, v := range views {
		out[v.Name] = v.Source
	}
	return out, nil
}
