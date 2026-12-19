// Package apikey is the format of API keys, shared by core, which creates
// them, and auth, which exchanges them for access tokens.
package apikey

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/gaucho-racing/mapache/pkg/id"
)

// New returns a key as "<key id>.<secret>" and the hash to store. The secret
// is 256 random bits, so a slow hash adds nothing.
func New() (keyID, raw string, hash []byte, err error) {
	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		return "", "", nil, fmt.Errorf("generate api key: %w", err)
	}
	keyID = id.New(id.APIKey)
	secret := base64.RawURLEncoding.EncodeToString(secretBytes)
	sum := sha256.Sum256([]byte(secret))
	return keyID, keyID + "." + secret, sum[:], nil
}

func Parse(raw string) (keyID, secret string, ok bool) {
	keyID, secret, ok = strings.Cut(strings.TrimSpace(raw), ".")
	if !ok || !strings.HasPrefix(keyID, string(id.APIKey)+"_") || secret == "" {
		return "", "", false
	}
	return keyID, secret, true
}

func Matches(secret string, hash []byte) bool {
	sum := sha256.Sum256([]byte(secret))
	return subtle.ConstantTimeCompare(sum[:], hash) == 1
}
