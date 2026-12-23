package authtoken

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gaucho-racing/mapache/pkg/model"
)

var (
	ErrUnknownKey      = errors.New("token was signed by an unknown key")
	ErrEmailUnverified = errors.New("verify your email address to continue")
)

// minRefetch stops tokens with made-up kids from hammering auth's JWKS.
const minRefetch = 30 * time.Second

// Verifier checks access tokens in services other than auth, using the keys
// auth publishes at its JWKS endpoint. Keys are cached and refetched only when
// a token names a kid the cache does not have.
type Verifier struct {
	url    string
	issuer string
	client *http.Client

	mu        sync.Mutex
	keys      map[string]ed25519.PublicKey
	fetchedAt time.Time
}

func NewVerifier(authServiceURL, issuer string) *Verifier {
	return &Verifier{
		issuer: issuer,
		url:    strings.TrimSuffix(authServiceURL, "/") + JWKSPath,
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

func (v *Verifier) Verify(ctx context.Context, raw string) (*Claims, error) {
	claims, err := Parse(raw, v.issuer, func(kid string) (ed25519.PublicKey, error) { return v.key(ctx, kid) })
	if err != nil {
		return nil, err
	}
	if claims.EntityType == model.EntityTypeUser && !claims.EmailVerified {
		return nil, ErrEmailUnverified
	}
	return claims, nil
}

func (v *Verifier) key(ctx context.Context, kid string) (ed25519.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if key, ok := v.keys[kid]; ok {
		return key, nil
	}
	if time.Since(v.fetchedAt) < minRefetch {
		return nil, ErrUnknownKey
	}
	keys, err := v.fetch(ctx)
	v.fetchedAt = time.Now()
	if err != nil {
		return nil, err
	}
	v.keys = keys
	if key, ok := keys[kid]; ok {
		return key, nil
	}
	return nil, ErrUnknownKey
}

func (v *Verifier) fetch(ctx context.Context) (map[string]ed25519.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.url, nil)
	if err != nil {
		return nil, fmt.Errorf("build JWKS request: %w", err)
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch JWKS: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch JWKS: status %d", resp.StatusCode)
	}
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Crv string `json:"crv"`
			X   string `json:"x"`
			Kid string `json:"kid"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&set); err != nil {
		return nil, fmt.Errorf("decode JWKS: %w", err)
	}
	keys := make(map[string]ed25519.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if k.Kty != "OKP" || k.Crv != "Ed25519" {
			continue
		}
		x, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil || len(x) != ed25519.PublicKeySize {
			continue
		}
		keys[k.Kid] = ed25519.PublicKey(x)
	}
	return keys, nil
}
