package token

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/golang-jwt/jwt/v5"
)

func newSigner(t *testing.T) *Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return NewSigner(key, 15*time.Minute)
}

func TestIssueVerifyRoundTrip(t *testing.T) {
	s := newSigner(t)
	issued, err := s.Issue("usr_01JGY5FZ7RQV8S3N0X4M6K2W1H", model.EntityTypeUser)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := s.Verify(issued.Token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.Subject != "usr_01JGY5FZ7RQV8S3N0X4M6K2W1H" || claims.EntityType != model.EntityTypeUser || claims.ID != issued.JTI {
		t.Fatalf("unexpected claims %+v", claims)
	}
}

func TestVerifyRejectsExpired(t *testing.T) {
	s := newSigner(t)
	issued, err := s.Issue("usr_x", model.EntityTypeUser)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Now().Add(time.Hour) }
	if _, err := s.Verify(issued.Token); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Verify(expired) = %v, want ErrInvalid", err)
	}
}

func TestVerifyRejectsOtherKey(t *testing.T) {
	issued, err := newSigner(t).Issue("usr_x", model.EntityTypeUser)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newSigner(t).Verify(issued.Token); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Verify(foreign key) = %v, want ErrInvalid", err)
	}
}

func TestVerifyRejectsAlgNone(t *testing.T) {
	s := newSigner(t)
	unsigned := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.RegisteredClaims{
		Issuer: Issuer, Subject: "usr_x", Audience: jwt.ClaimStrings{Audience},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	})
	raw, err := unsigned.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Verify(raw); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Verify(alg=none) = %v, want ErrInvalid", err)
	}
}

func TestJWKSMatchesSigningKey(t *testing.T) {
	s := newSigner(t)
	set := s.JWKS()
	if len(set.Keys) != 1 {
		t.Fatalf("got %d keys, want 1", len(set.Keys))
	}
	x, err := base64.RawURLEncoding.DecodeString(set.Keys[0].X)
	if err != nil {
		t.Fatal(err)
	}
	if !ed25519.PublicKey(x).Equal(s.key.Public()) {
		t.Fatal("JWKS x does not match the signing key")
	}
}
