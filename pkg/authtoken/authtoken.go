// Package authtoken holds the access token rules shared by the service that
// issues tokens and every service that verifies them.
package authtoken

import "time"

const (
	Algorithm = "EdDSA"
	Issuer    = "mapache-auth"
	Audience  = "mapache"
	Leeway    = 30 * time.Second
	JWKSPath  = "/auth/jwks.json"
)
