// Package authtoken holds the access token rules shared by the service that
// issues tokens and every service that verifies them.
package authtoken

import "time"

const (
	// Type is the JWT typ header for access tokens (RFC 9068). Verifiers must
	// require it so other tokens signed by the same key, like future OIDC ID
	// tokens, can never be used as access tokens.
	Type      = "at+jwt"
	Algorithm = "EdDSA"
	Audience  = "mapache"
	DevIssuer = "https://mapache-development.racing"
	Leeway    = 30 * time.Second
	JWKSPath  = "/auth/jwks.json"
)
