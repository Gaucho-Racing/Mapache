package token

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/golang-jwt/jwt/v5"
)

const (
	Issuer   = "mapache-auth"
	Audience = "mapache"
)

var ErrInvalid = errors.New("invalid access token")

type Claims struct {
	EntityType model.EntityType `json:"ent"`
	jwt.RegisteredClaims
}

type Issued struct {
	Token     string
	JTI       string
	ExpiresAt time.Time
}

type Signer struct {
	key ed25519.PrivateKey
	kid string
	ttl time.Duration
	now func() time.Time
}

func NewSigner(key ed25519.PrivateKey, ttl time.Duration) *Signer {
	pub := key.Public().(ed25519.PublicKey)
	sum := sha256.Sum256(pub)
	return &Signer{
		key: key,
		kid: base64.RawURLEncoding.EncodeToString(sum[:8]),
		ttl: ttl,
		now: time.Now,
	}
}

func (s *Signer) TTL() time.Duration { return s.ttl }

func (s *Signer) Issue(entityID string, entityType model.EntityType) (Issued, error) {
	now := s.now().UTC().Truncate(time.Second)
	jti := id.New(id.AccessToken)
	claims := Claims{
		EntityType: entityType,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    Issuer,
			Subject:   entityID,
			Audience:  jwt.ClaimStrings{Audience},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
			ID:        jti,
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	t.Header["kid"] = s.kid
	signed, err := t.SignedString(s.key)
	if err != nil {
		return Issued{}, fmt.Errorf("sign access token: %w", err)
	}
	return Issued{Token: signed, JTI: jti, ExpiresAt: claims.ExpiresAt.Time}, nil
}

func (s *Signer) Verify(raw string) (*Claims, error) {
	var claims Claims
	_, err := jwt.ParseWithClaims(raw, &claims,
		func(*jwt.Token) (any, error) { return s.key.Public(), nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithIssuer(Issuer),
		jwt.WithAudience(Audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30*time.Second),
		jwt.WithTimeFunc(s.now),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if claims.Subject == "" {
		return nil, fmt.Errorf("%w: missing subject", ErrInvalid)
	}
	return &claims, nil
}

type JWK struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Use string `json:"use"`
}

type JWKSet struct {
	Keys []JWK `json:"keys"`
}

// JWKS publishes the verification key (RFC 8037 OKP form) so other services
// can validate access tokens without calling auth.
func (s *Signer) JWKS() JWKSet {
	pub := s.key.Public().(ed25519.PublicKey)
	return JWKSet{Keys: []JWK{{
		Kty: "OKP",
		Crv: "Ed25519",
		X:   base64.RawURLEncoding.EncodeToString(pub),
		Kid: s.kid,
		Alg: jwt.SigningMethodEdDSA.Alg(),
		Use: "sig",
	}}}
}
