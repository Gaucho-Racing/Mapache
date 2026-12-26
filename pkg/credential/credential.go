package credential

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"github.com/gaucho-racing/mapache/pkg/ratelimit"
)

var (
	ErrInvalidCredential = errors.New("invalid api key or access token")
	ErrNotConnected      = errors.New("this key is no longer connected to a vehicle")
	ErrDevicesOnly       = errors.New("only devices can upload signals")
	ErrDisabled          = errors.New("this device is disabled")
	ErrArchived          = errors.New("this vehicle is archived")
	ErrKeyRevoked        = errors.New("this key is revoked or expired")
	ErrUnavailable       = errors.New("cannot verify credentials right now; retry later")
	ErrMembersOnly       = errors.New("only members of an organization can read its ingest activity")
	ErrNotMember         = errors.New("organization not found")
	ErrVehicleNotFound   = errors.New("vehicle not found")
)

// Uploader is who an upload is attributed to, worked out from its credential
// alone: nothing in the request body can change it.
type Uploader struct {
	KeyID        string
	EntityID     string
	OrgID        string
	VehicleID    string
	DeviceID     string
	KeyExpiresAt *time.Time
	Limits       map[string]ratelimit.Value
}

// Identity is who a credential belongs to.
type Identity struct {
	KeyID      string           `json:"key_id"`
	EntityID   string           `json:"entity_id"`
	EntityType model.EntityType `json:"entity_type"`
}

type connection struct {
	KeyID             string                     `json:"key_id"`
	OrgID             string                     `json:"org_id"`
	VehicleID         string                     `json:"vehicle_id"`
	DeviceID          string                     `json:"device_id"`
	DeviceDisabledAt  *time.Time                 `json:"device_disabled_at"`
	VehicleArchivedAt *time.Time                 `json:"vehicle_archived_at"`
	KeyRevokedAt      *time.Time                 `json:"key_revoked_at"`
	KeyExpiresAt      *time.Time                 `json:"key_expires_at"`
	Limits            map[string]ratelimit.Value `json:"limits"`
}

type cached[T any] struct {
	value   T
	expires time.Time
}

// Resolver turns a bearer credential into an Uploader. Only successful
// lookups are cached, so revoking a key, disabling a device or archiving a
// vehicle takes effect within one TTL.
type Resolver struct {
	verifier *authtoken.Verifier
	authURL  string
	coreURL  string
	ttl      time.Duration
	client   *http.Client

	mu sync.Mutex
	// Keyed by a hash of the whole raw key, never the key ID: the ID is not
	// secret, so a cache hit on it would let a wrong secret through.
	keys    map[[sha256.Size]byte]cached[Identity]
	conns   map[string]cached[connection]
	members map[string]cached[Member]
}

func NewResolver(authURL, coreURL, issuer string, ttl time.Duration) *Resolver {
	r := &Resolver{
		verifier: authtoken.NewVerifier(authURL, issuer),
		authURL:  authURL,
		coreURL:  coreURL,
		ttl:      ttl,
		client:   &http.Client{Timeout: 5 * time.Second},
		keys:     map[[sha256.Size]byte]cached[Identity]{},
		conns:    map[string]cached[connection]{},
		members:  map[string]cached[Member]{},
	}
	go r.evictExpired()
	return r
}

func (r *Resolver) Resolve(ctx context.Context, bearer string) (*Uploader, error) {
	var id *Identity
	var err error
	if strings.HasPrefix(bearer, "mpk_") {
		id, err = r.Introspect(ctx, bearer)
	} else {
		id, err = r.verifyToken(ctx, bearer)
	}
	if err != nil {
		return nil, err
	}
	if id.EntityType != model.EntityTypeDevice || id.KeyID == "" {
		return nil, ErrDevicesOnly
	}
	up, err := r.ResolveKeyID(ctx, id.KeyID)
	if up != nil && up.EntityID != id.EntityID {
		return nil, ErrNotConnected
	}
	return up, err
}

// ResolveKeyID attributes a message by the key ID alone. It is only for
// callers that already proved the key, such as EMQX authenticating a client
// and then allowing it to publish only to that key's topic.
//
// When the key is still connected but cannot upload (revoked, expired, its
// device disabled or its vehicle archived) the Uploader is returned along
// with the error, only so the refusal can be shown on the ingest page.
func (r *Resolver) ResolveKeyID(ctx context.Context, keyID string) (*Uploader, error) {
	conn, err := r.connection(ctx, keyID)
	if err != nil {
		return nil, err
	}
	up := &Uploader{
		KeyID: keyID, EntityID: conn.DeviceID, OrgID: conn.OrgID, VehicleID: conn.VehicleID, DeviceID: conn.DeviceID,
		KeyExpiresAt: conn.KeyExpiresAt, Limits: ratelimit.Effective(conn.Limits),
	}
	switch {
	case conn.KeyRevokedAt != nil, conn.KeyExpiresAt != nil && !time.Now().Before(*conn.KeyExpiresAt):
		return up, ErrKeyRevoked
	case conn.DeviceDisabledAt != nil:
		return up, ErrDisabled
	case conn.VehicleArchivedAt != nil:
		return up, ErrArchived
	}
	return up, nil
}

// Member is who an access token belongs to within one organization.
type Member struct {
	EntityID    string
	Owner       bool
	Permissions []string
}

func (m Member) Can(p permission.Permission) bool {
	return m.Owner || slices.Contains(m.Permissions, string(p))
}

// RequireMember checks that an access token belongs to a member of the
// organization and returns the member's entity ID.
func (r *Resolver) RequireMember(ctx context.Context, bearer, orgID string) (string, error) {
	m, err := r.RequireAccess(ctx, bearer, orgID)
	if err != nil {
		return "", err
	}
	return m.EntityID, nil
}

// RequireAccess checks that an access token belongs to a member of the
// organization and returns the member's permissions there. Only successful
// checks are cached, so removing a member or a role takes effect within one
// TTL.
func (r *Resolver) RequireAccess(ctx context.Context, bearer, orgID string) (*Member, error) {
	if strings.HasPrefix(bearer, "mpk_") {
		return nil, ErrMembersOnly
	}
	claims, err := r.verifier.Verify(ctx, bearer)
	if errors.Is(err, authtoken.ErrEmailUnverified) {
		return nil, err
	}
	if err != nil {
		return nil, ErrInvalidCredential
	}
	if claims.EntityType == model.EntityTypeDevice {
		return nil, ErrMembersOnly
	}
	cacheKey := orgID + "/" + claims.Subject
	r.mu.Lock()
	hit, ok := r.members[cacheKey]
	r.mu.Unlock()
	if ok && time.Now().Before(hit.expires) {
		m := hit.value
		return &m, nil
	}

	var access struct {
		Owner       bool     `json:"owner"`
		Permissions []string `json:"permissions"`
	}
	target := r.coreURL + "/internal/orgs/" + url.PathEscape(orgID) + "/members/" + url.PathEscape(claims.Subject)
	status, err := r.do(ctx, http.MethodGet, target, nil, &access)
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusNotFound:
		return nil, ErrNotMember
	case status != http.StatusOK:
		return nil, fmt.Errorf("%w: core answered %d", ErrUnavailable, status)
	}
	m := Member{EntityID: claims.Subject, Owner: access.Owner, Permissions: access.Permissions}
	r.mu.Lock()
	r.members[cacheKey] = cached[Member]{value: m, expires: time.Now().Add(r.ttl)}
	r.mu.Unlock()
	return &m, nil
}

type Vehicle struct {
	ID         string     `json:"id"`
	OrgID      string     `json:"org_id"`
	ArchivedAt *time.Time `json:"archived_at"`
}

// Vehicle looks a vehicle up in core, uncached, for writes that must not
// outlive an archive.
func (r *Resolver) Vehicle(ctx context.Context, orgID, vehicleID string) (*Vehicle, error) {
	var v Vehicle
	target := r.coreURL + "/internal/orgs/" + url.PathEscape(orgID) + "/vehicles/" + url.PathEscape(vehicleID)
	status, err := r.do(ctx, http.MethodGet, target, nil, &v)
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusNotFound:
		return nil, ErrVehicleNotFound
	case status != http.StatusOK:
		return nil, fmt.Errorf("%w: core answered %d", ErrUnavailable, status)
	}
	return &v, nil
}

func (r *Resolver) verifyToken(ctx context.Context, raw string) (*Identity, error) {
	claims, err := r.verifier.Verify(ctx, raw)
	if err != nil {
		return nil, ErrInvalidCredential
	}
	return &Identity{KeyID: claims.APIKeyID, EntityID: claims.Subject, EntityType: claims.EntityType}, nil
}

// Introspect checks a raw API key with auth. Only successful checks are cached.
func (r *Resolver) Introspect(ctx context.Context, raw string) (*Identity, error) {
	hash := sha256.Sum256([]byte(raw))
	r.mu.Lock()
	hit, ok := r.keys[hash]
	r.mu.Unlock()
	if ok && time.Now().Before(hit.expires) {
		return &hit.value, nil
	}

	body, err := json.Marshal(map[string]string{"api_key": raw})
	if err != nil {
		return nil, err
	}
	var id Identity
	status, err := r.do(ctx, http.MethodPost, r.authURL+"/internal/keys/introspect", body, &id)
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusUnauthorized:
		return nil, ErrInvalidCredential
	case status == http.StatusForbidden:
		return nil, ErrDisabled
	case status != http.StatusOK:
		return nil, fmt.Errorf("%w: auth answered %d", ErrUnavailable, status)
	}
	r.mu.Lock()
	r.keys[hash] = cached[Identity]{value: id, expires: time.Now().Add(r.ttl)}
	r.mu.Unlock()
	return &id, nil
}

func (r *Resolver) connection(ctx context.Context, keyID string) (*connection, error) {
	r.mu.Lock()
	hit, ok := r.conns[keyID]
	r.mu.Unlock()
	if ok && time.Now().Before(hit.expires) {
		return &hit.value, nil
	}

	var conn connection
	status, err := r.do(ctx, http.MethodGet, r.coreURL+"/internal/keys/"+url.PathEscape(keyID)+"/connection", nil, &conn)
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusNotFound:
		return nil, ErrNotConnected
	case status != http.StatusOK:
		return nil, fmt.Errorf("%w: core answered %d", ErrUnavailable, status)
	}
	r.mu.Lock()
	r.conns[keyID] = cached[connection]{value: conn, expires: time.Now().Add(r.ttl)}
	r.mu.Unlock()
	return &conn, nil
}

func (r *Resolver) do(ctx context.Context, method, target string, body []byte, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return 0, fmt.Errorf("%w: decode %s: %v", ErrUnavailable, target, err)
		}
	}
	return resp.StatusCode, nil
}

func (r *Resolver) evictExpired() {
	for range time.Tick(time.Minute) {
		now := time.Now()
		r.mu.Lock()
		for k, v := range r.keys {
			if now.After(v.expires) {
				delete(r.keys, k)
			}
		}
		for k, v := range r.conns {
			if now.After(v.expires) {
				delete(r.conns, k)
			}
		}
		for k, v := range r.members {
			if now.After(v.expires) {
				delete(r.members, k)
			}
		}
		r.mu.Unlock()
	}
}
