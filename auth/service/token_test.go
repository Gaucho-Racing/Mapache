package service

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/golang-jwt/jwt/v5"
)

func setupKey(t *testing.T) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	setSigningKey(key)
	t.Cleanup(func() { now = time.Now })
}

func validClaims() Claims {
	issuedAt := time.Now().Truncate(time.Second)
	return Claims{
		EntityType: model.EntityTypeUser,
		SessionID:  "ses_test",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    authtoken.Issuer,
			Subject:   "ent_test",
			Audience:  jwt.ClaimStrings{authtoken.Audience},
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			ExpiresAt: jwt.NewNumericDate(issuedAt.Add(AccessTTL)),
		},
	}
}

func sign(t *testing.T, method jwt.SigningMethod, key any, claims Claims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestAccessTokenRoundTrip(t *testing.T) {
	setupKey(t)
	token, jti, expiresAt, err := IssueAccessToken("ent_test", model.EntityTypeUser, "ses_test")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ValidateJWT(token)
	if err != nil {
		t.Fatalf("ValidateJWT: %v", err)
	}
	if claims.Subject != "ent_test" || claims.EntityType != model.EntityTypeUser || claims.SessionID != "ses_test" || claims.ID != jti {
		t.Fatalf("claims = %+v", claims)
	}
	if !claims.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("exp = %v, want %v", claims.ExpiresAt, expiresAt)
	}
}

func TestValidateJWTRejects(t *testing.T) {
	setupKey(t)
	_, otherKey, _ := ed25519.GenerateKey(rand.Reader)
	publicKey := signingKey.Public().(ed25519.PublicKey)

	withClaims := func(edit func(*Claims)) Claims {
		c := validClaims()
		edit(&c)
		return c
	}
	cases := map[string]string{
		"signed by another key":           sign(t, jwt.SigningMethodEdDSA, otherKey, validClaims()),
		"alg none":                        sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, validClaims()),
		"HS256 keyed with the public key": sign(t, jwt.SigningMethodHS256, []byte(publicKey), validClaims()),
		"wrong issuer":                    sign(t, jwt.SigningMethodEdDSA, signingKey, withClaims(func(c *Claims) { c.Issuer = "someone-else" })),
		"wrong audience": sign(t, jwt.SigningMethodEdDSA, signingKey, withClaims(func(c *Claims) {
			c.Audience = jwt.ClaimStrings{"other"}
		})),
		"no expiry": sign(t, jwt.SigningMethodEdDSA, signingKey, withClaims(func(c *Claims) { c.ExpiresAt = nil })),
		"expired": sign(t, jwt.SigningMethodEdDSA, signingKey, withClaims(func(c *Claims) {
			c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-authtoken.Leeway - time.Second))
		})),
	}
	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ValidateJWT(token); err == nil {
				t.Fatal("token accepted")
			}
		})
	}
}

func TestAccessTokenExpiresAfterTTL(t *testing.T) {
	setupKey(t)
	token, _, _, err := IssueAccessToken("ent_test", model.EntityTypeUser, "ses_test")
	if err != nil {
		t.Fatal(err)
	}
	now = func() time.Time { return time.Now().Add(AccessTTL + authtoken.Leeway + time.Second) }
	if _, err := ValidateJWT(token); err == nil {
		t.Fatal("expired token accepted")
	}
}
