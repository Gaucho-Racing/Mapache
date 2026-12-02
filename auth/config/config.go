package config

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
)

type Config struct {
	Port        string
	DatabaseURL string
	Production  bool
	SigningKey  ed25519.PrivateKey
	// EphemeralKey is set when no AUTH_SIGNING_KEY was given outside
	// production, so access tokens stop verifying after a restart.
	EphemeralKey bool
	// TrustedProxyHops is how many reverse proxies sit in front of the
	// service. The client IP is read that many entries from the right of
	// X-Forwarded-For; 0 uses the TCP peer address.
	TrustedProxyHops int
}

func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:        getenv("PORT"),
		DatabaseURL: getenv("DATABASE_URL"),
		Production:  getenv("ENV") == "PROD",
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is not set")
	}

	if hops := getenv("TRUSTED_PROXY_HOPS"); hops != "" {
		n, err := strconv.Atoi(hops)
		if err != nil || n < 0 {
			return Config{}, fmt.Errorf("TRUSTED_PROXY_HOPS: %q is not a non-negative integer", hops)
		}
		cfg.TrustedProxyHops = n
	}

	key, err := signingKey(getenv("AUTH_SIGNING_KEY"))
	switch {
	case err != nil:
		return Config{}, err
	case key != nil:
		cfg.SigningKey = key
	case cfg.Production:
		return Config{}, errors.New("AUTH_SIGNING_KEY is required when ENV=PROD")
	default:
		_, cfg.SigningKey, err = ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return Config{}, fmt.Errorf("generate ephemeral signing key: %w", err)
		}
		cfg.EphemeralKey = true
	}
	return cfg, nil
}

// signingKey decodes a base64 Ed25519 seed, e.g. the output of
// `openssl rand -base64 32`.
func signingKey(encoded string) (ed25519.PrivateKey, error) {
	if encoded == "" {
		return nil, nil
	}
	seed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("AUTH_SIGNING_KEY is not valid base64: %w", err)
	}
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("AUTH_SIGNING_KEY must decode to %d bytes, got %d", ed25519.SeedSize, len(seed))
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
