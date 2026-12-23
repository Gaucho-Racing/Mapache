package service

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/gaucho-racing/mapache/auth/config"
	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gaucho-racing/mapache/pkg/id"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/golang-jwt/jwt/v5"
)

const AccessTTL = 15 * time.Minute

var signingKey ed25519.PrivateKey
var keyID string

type JWK struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Use string `json:"use"`
}

func InitializeKeys() {
	if config.SigningKey == "" {
		slog.Warn("AUTH_SIGNING_KEY is not set, using a random key; access tokens won't survive a restart")
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			slog.Error("failed to generate signing key", "error", err)
			os.Exit(1)
		}
		setSigningKey(key)
		return
	}
	seed, err := base64.StdEncoding.DecodeString(config.SigningKey)
	if err != nil || len(seed) != ed25519.SeedSize {
		slog.Error("AUTH_SIGNING_KEY must be a base64-encoded 32 byte seed")
		os.Exit(1)
	}
	setSigningKey(ed25519.NewKeyFromSeed(seed))
}

func setSigningKey(key ed25519.PrivateKey) {
	signingKey = key
	sum := sha256.Sum256(key.Public().(ed25519.PublicKey))
	keyID = base64.RawURLEncoding.EncodeToString(sum[:8])
}

func IssueAccessToken(entityID string, entityType model.EntityType, emailVerified bool, sessionID, apiKeyID string) (token string, jti string, err error) {
	issuedAt := time.Now().UTC().Truncate(time.Second)
	jti = id.New(id.AccessToken)
	claims := authtoken.Claims{
		EntityType:    entityType,
		SessionID:     sessionID,
		APIKeyID:      apiKeyID,
		EmailVerified: emailVerified,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    config.Issuer,
			Subject:   entityID,
			Audience:  jwt.ClaimStrings{authtoken.Audience},
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			NotBefore: jwt.NewNumericDate(issuedAt),
			ExpiresAt: jwt.NewNumericDate(issuedAt.Add(AccessTTL)),
			ID:        jti,
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	t.Header["kid"] = keyID
	t.Header["typ"] = authtoken.Type
	token, err = t.SignedString(signingKey)
	if err != nil {
		return "", "", fmt.Errorf("sign access token: %w", err)
	}
	return token, jti, nil
}

func ValidateJWT(token string) (*authtoken.Claims, error) {
	return authtoken.Parse(token, config.Issuer, func(string) (ed25519.PublicKey, error) {
		return signingKey.Public().(ed25519.PublicKey), nil
	})
}

// JWKS publishes the public key so other services can verify access tokens
// without calling auth.
func JWKS() map[string][]JWK {
	return map[string][]JWK{"keys": {{
		Kty: "OKP",
		Crv: "Ed25519",
		X:   base64.RawURLEncoding.EncodeToString(signingKey.Public().(ed25519.PublicKey)),
		Kid: keyID,
		Alg: authtoken.Algorithm,
		Use: "sig",
	}}}
}
