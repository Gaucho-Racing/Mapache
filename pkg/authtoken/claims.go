package authtoken

import (
	"crypto/ed25519"
	"errors"

	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/golang-jwt/jwt/v5"
)

var ErrWrongTokenType = errors.New("token is not an access token")

type Claims struct {
	EntityType model.EntityType `json:"type"`
	SessionID  string           `json:"sid,omitempty"`
	// APIKeyID is set on tokens exchanged from an API key.
	APIKeyID string `json:"key,omitempty"`
	// EmailVerified is only meaningful on user tokens. Verifiers refuse user
	// tokens without it, so an account can do nothing until its email is
	// confirmed except what auth itself allows.
	EmailVerified bool `json:"email_verified,omitempty"`
	jwt.RegisteredClaims
}

// Parse verifies an access token's signature, typ header and registered
// claims against issuer. key resolves the token's kid to the public key that signed it.
func Parse(raw, issuer string, key func(kid string) (ed25519.PublicKey, error)) (*Claims, error) {
	var claims Claims
	_, err := jwt.ParseWithClaims(raw, &claims,
		func(t *jwt.Token) (any, error) {
			if typ, _ := t.Header["typ"].(string); typ != Type {
				return nil, ErrWrongTokenType
			}
			kid, _ := t.Header["kid"].(string)
			return key(kid)
		},
		jwt.WithValidMethods([]string{Algorithm}),
		jwt.WithIssuer(issuer),
		jwt.WithAudience(Audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(Leeway),
	)
	if err != nil {
		return nil, err
	}
	return &claims, nil
}
