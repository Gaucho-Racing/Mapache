package service

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/admin/config"
	"github.com/gaucho-racing/mapache/pkg/authtoken"
	"github.com/golang-jwt/jwt/v5"
)

type Check struct {
	Name   string
	OK     bool
	Detail string
}

type Claim struct {
	Name  string
	Value string
	Time  *time.Time
	Link  string
}

type TokenInspection struct {
	Error   string
	Header  string
	Payload string
	Claims  []Claim
	Checks  []Check
	Valid   bool
	Entity  *Entity
	Session *Session
}

var claimOrder = []string{"iss", "sub", "aud", "type", "sid", "key", "iat", "nbf", "exp", "jti"}

var httpClient = &http.Client{Timeout: 5 * time.Second}

// InspectToken decodes an access token and checks it the way auth does, one
// rule at a time, so a failing token shows exactly which rule it breaks.
func InspectToken(ctx context.Context, raw string) *TokenInspection {
	raw = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "Bearer "))
	result := &TokenInspection{}

	claims := jwt.MapClaims{}
	token, parts, err := jwt.NewParser().ParseUnverified(raw, claims)
	if err != nil {
		result.Error = "Not a decodable JWT: " + err.Error()
		return result
	}
	result.Header = prettySegment(parts[0])
	result.Payload = prettySegment(parts[1])
	result.Claims = listClaims(claims)

	now := time.Now()
	alg, _ := token.Header["alg"].(string)
	kid, _ := token.Header["kid"].(string)
	typ, _ := token.Header["typ"].(string)
	result.Checks = append(result.Checks, Check{"Token type", typ == authtoken.Type, fmt.Sprintf("typ is %q, want %q", typ, authtoken.Type)})
	result.Checks = append(result.Checks, Check{"Algorithm", alg == authtoken.Algorithm, fmt.Sprintf("alg is %q, want %q", alg, authtoken.Algorithm)})
	result.Checks = append(result.Checks, signatureChecks(ctx, raw, kid)...)
	result.Checks = append(result.Checks, claimChecks(claims, now)...)

	result.Valid = !slices.ContainsFunc(result.Checks, func(c Check) bool { return !c.OK })

	if sub, _ := claims["sub"].(string); sub != "" {
		if e, err := GetEntity(ctx, sub); err == nil {
			result.Entity = e
		}
	}
	if sid, _ := claims["sid"].(string); sid != "" {
		if s, err := GetSession(ctx, sid); err == nil {
			result.Session = s
		}
	}
	return result
}

func signatureChecks(ctx context.Context, raw, kid string) []Check {
	keys, err := fetchJWKS(ctx)
	if err != nil {
		return []Check{{"Signing key", false, "could not fetch JWKS from auth: " + err.Error()}}
	}
	key, ok := keys[kid]
	if !ok {
		return []Check{{"Signing key", false, fmt.Sprintf("kid %q is not in auth's JWKS", kid)}}
	}
	checks := []Check{{"Signing key", true, fmt.Sprintf("kid %q is published by auth", kid)}}
	_, err = jwt.NewParser(jwt.WithValidMethods([]string{authtoken.Algorithm}), jwt.WithoutClaimsValidation()).
		Parse(raw, func(*jwt.Token) (any, error) { return key, nil })
	if err != nil {
		return append(checks, Check{"Signature", false, err.Error()})
	}
	return append(checks, Check{"Signature", true, "verifies against the published key"})
}

func claimChecks(claims jwt.MapClaims, now time.Time) []Check {
	var checks []Check

	iss, _ := claims.GetIssuer()
	checks = append(checks, Check{"Issuer", iss == config.Issuer, fmt.Sprintf("iss is %q, want %q", iss, config.Issuer)})

	aud, _ := claims.GetAudience()
	checks = append(checks, Check{"Audience", slices.Contains(aud, authtoken.Audience), fmt.Sprintf("aud is %q, must include %q", []string(aud), authtoken.Audience)})

	switch exp, err := claims.GetExpirationTime(); {
	case err != nil || exp == nil:
		checks = append(checks, Check{"Expiration", false, "exp is missing or malformed"})
	case now.After(exp.Add(authtoken.Leeway)):
		checks = append(checks, Check{"Expiration", false, "expired " + now.Sub(exp.Time).Round(time.Second).String() + " ago"})
	default:
		checks = append(checks, Check{"Expiration", true, "expires in " + exp.Sub(now).Round(time.Second).String()})
	}

	if nbf, err := claims.GetNotBefore(); err != nil {
		checks = append(checks, Check{"Not before", false, "nbf is malformed"})
	} else if nbf != nil && now.Add(authtoken.Leeway).Before(nbf.Time) {
		checks = append(checks, Check{"Not before", false, "not valid for another " + nbf.Sub(now).Round(time.Second).String()})
	}

	if iat, err := claims.GetIssuedAt(); err != nil {
		checks = append(checks, Check{"Issued at", false, "iat is malformed"})
	} else if iat != nil && now.Add(authtoken.Leeway).Before(iat.Time) {
		checks = append(checks, Check{"Issued at", false, "issued in the future"})
	}
	return checks
}

func fetchJWKS(ctx context.Context) (map[string]ed25519.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, config.AuthServiceURL+authtoken.JWKSPath, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s returned %d", authtoken.JWKSPath, resp.StatusCode)
	}
	var body struct {
		Keys []struct {
			Kty, Crv, X, Kid string
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode JWKS: %w", err)
	}
	keys := make(map[string]ed25519.PublicKey, len(body.Keys))
	for _, k := range body.Keys {
		x, err := base64.RawURLEncoding.DecodeString(k.X)
		if k.Kty != "OKP" || k.Crv != "Ed25519" || err != nil || len(x) != ed25519.PublicKeySize {
			continue
		}
		keys[k.Kid] = ed25519.PublicKey(x)
	}
	if len(keys) == 0 {
		return nil, errors.New("JWKS has no Ed25519 keys")
	}
	return keys, nil
}

func listClaims(claims jwt.MapClaims) []Claim {
	names := make([]string, 0, len(claims))
	for name := range claims {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := slices.Index(claimOrder, names[i]), slices.Index(claimOrder, names[j])
		switch {
		case a >= 0 && b >= 0:
			return a < b
		case a >= 0 || b >= 0:
			return a >= 0
		default:
			return names[i] < names[j]
		}
	})

	out := make([]Claim, 0, len(names))
	for _, name := range names {
		c := Claim{Name: name, Value: claimValue(claims[name])}
		switch name {
		case "iat", "nbf", "exp":
			if n, ok := claims[name].(float64); ok {
				t := time.Unix(int64(n), 0)
				c.Time = &t
			}
		case "sub":
			c.Link = "/entities/" + c.Value
		case "sid":
			c.Link = "/sessions/" + c.Value
		}
		out = append(out, c)
	}
	return out
}

func claimValue(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case float64:
		return fmt.Sprintf("%.0f", val)
	default:
		b, _ := json.Marshal(val)
		return string(b)
	}
}

func prettySegment(segment string) string {
	raw, err := base64.RawURLEncoding.DecodeString(segment)
	if err != nil {
		return segment
	}
	var out bytes.Buffer
	if err := json.Indent(&out, raw, "", "  "); err != nil {
		return string(raw)
	}
	return out.String()
}
