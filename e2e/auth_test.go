package e2e

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRegister(t *testing.T) {
	email := "E2E-Mixed-" + newEmail()
	var e entity
	call(t, http.MethodPost, "/api/auth/register", map[string]string{"email": email, "password": testPassword}, "").
		expect(t, http.StatusCreated).decode(t, &e)
	if !strings.HasPrefix(e.ID, "ent_") || e.Type != "user" || e.Email != email || e.DisabledAt != nil {
		t.Fatalf("registered entity = %+v", e)
	}

	rejected := []struct {
		name   string
		body   any
		status int
	}{
		{"duplicate email in another case", map[string]string{"email": strings.ToLower(email), "password": testPassword}, http.StatusConflict},
		{"invalid email", map[string]string{"email": "not-an-email", "password": testPassword}, http.StatusBadRequest},
		{"email with display name", map[string]string{"email": "Driver <" + newEmail() + ">", "password": testPassword}, http.StatusBadRequest},
		{"short password", map[string]string{"email": newEmail(), "password": "short"}, http.StatusBadRequest},
		{"missing password", map[string]string{"email": newEmail()}, http.StatusBadRequest},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			call(t, http.MethodPost, "/api/auth/register", tc.body, "").expect(t, tc.status)
		})
	}

	var credentials int
	if err := db.QueryRow(`SELECT count(*) FROM auth.password_credentials WHERE entity_id = $1`, e.ID).Scan(&credentials); err != nil {
		t.Fatal(err)
	}
	if credentials != 1 {
		t.Errorf("entity has %d password credentials, want 1", credentials)
	}
}

func TestLogin(t *testing.T) {
	e := registerUser(t)
	before := time.Now()
	r := call(t, http.MethodPost, "/api/auth/login", map[string]string{"email": e.Email, "password": testPassword}, "").
		expect(t, http.StatusOK)
	var fields map[string]any
	r.decode(t, &fields)
	want := []string{"access_token", "expires_in", "refresh_expires_at", "refresh_token", "session_id", "token_type"}
	if got := slices.Sorted(maps.Keys(fields)); !slices.Equal(got, want) {
		t.Errorf("token response fields = %v, want %v", got, want)
	}
	var s session
	r.decode(t, &s)

	if s.TokenType != "Bearer" || !strings.HasPrefix(s.SessionID, "ses_") || !strings.HasPrefix(s.RefreshToken, "mprt_") {
		t.Fatalf("session = %+v", s)
	}
	if s.ExpiresIn != 900 {
		t.Errorf("expires_in = %d, want 900", s.ExpiresIn)
	}
	if d := s.RefreshExpiresAt.Sub(before); d < 7*24*time.Hour-time.Minute || d > 7*24*time.Hour+time.Minute {
		t.Errorf("session lifetime = %v, want about 7d", d)
	}

	header, claims, _ := splitJWT(t, s.AccessToken)
	if header["typ"] != "at+jwt" {
		t.Errorf("typ header = %v, want at+jwt", header["typ"])
	}
	if exp, _ := claims["exp"].(float64); exp-claims["iat"].(float64) != float64(s.ExpiresIn) {
		t.Errorf("exp - iat = %v, want expires_in %d", exp-claims["iat"].(float64), s.ExpiresIn)
	}
	wantClaims := map[string]any{"sub": e.ID, "type": "user", "sid": s.SessionID, "iss": "https://mapache-development.racing"}
	for k, v := range wantClaims {
		if claims[k] != v {
			t.Errorf("claim %s = %v, want %v", k, claims[k], v)
		}
	}
	if aud, _ := claims["aud"].([]any); len(aud) != 1 || aud[0] != "mapache" {
		t.Errorf("claim aud = %v, want [mapache]", claims["aud"])
	}
	if jti, _ := claims["jti"].(string); !strings.HasPrefix(jti, "mpat_") {
		t.Errorf("claim jti = %v, want mpat_ prefix", claims["jti"])
	}

	var ip, agent string
	if err := db.QueryRow(`SELECT host(ip), user_agent FROM auth.sessions WHERE id = $1`, s.SessionID).Scan(&ip, &agent); err != nil {
		t.Fatal(err)
	}
	if ip == "" || agent != userAgent {
		t.Errorf("session recorded ip %q, user agent %q", ip, agent)
	}

	loginAs(t, strings.ToUpper(e.Email), testPassword)

	unknown := newEmail()
	for _, creds := range []map[string]string{
		{"email": e.Email, "password": "wrong-password"},
		{"email": unknown, "password": testPassword},
	} {
		r := call(t, http.MethodPost, "/api/auth/login", creds, "").expect(t, http.StatusUnauthorized)
		if msg := r.message(t); msg != "invalid email or password" {
			t.Errorf("login failure message = %q", msg)
		}
	}

	if n := countEvents(t, `entity_id = $1 AND event = 'login_succeeded' AND method = 'password'`, e.ID); n != 2 {
		t.Errorf("login_succeeded events = %d, want 2", n)
	}
	if n := countEvents(t, `entity_id = $1 AND event = 'login_failed'`, e.ID); n != 1 {
		t.Errorf("login_failed events for the account = %d, want 1", n)
	}
	if n := countEvents(t, `entity_id IS NULL AND email = $1 AND event = 'login_failed'`, unknown); n != 1 {
		t.Errorf("login_failed events for the unknown email = %d, want 1", n)
	}
}

func TestAccessTokenVerifiesAgainstJWKS(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)

	header, _, signature := splitJWT(t, s.AccessToken)
	if header["alg"] != "EdDSA" {
		t.Fatalf("alg = %v, want EdDSA", header["alg"])
	}
	parts := strings.Split(s.AccessToken, ".")
	if !ed25519.Verify(publishedKey(t, header["kid"]), []byte(parts[0]+"."+parts[1]), signature) {
		t.Fatal("access token signature does not verify against the published key")
	}
}

func TestForgedAccessTokensAreRejected(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)
	header, claims, _ := splitJWT(t, s.AccessToken)
	published := publishedKey(t, header["kid"])
	_, otherKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	forgeries := map[string]string{
		"signed by another key": signJWT(t, header, claims, func(in []byte) []byte { return ed25519.Sign(otherKey, in) }),
		"alg none":              signJWT(t, withAlg(header, "none"), claims, func([]byte) []byte { return nil }),
		"HS256 keyed with the public key": signJWT(t, withAlg(header, "HS256"), claims, func(in []byte) []byte {
			mac := hmac.New(sha256.New, published)
			mac.Write(in)
			return mac.Sum(nil)
		}),
	}
	for name, token := range forgeries {
		t.Run(name, func(t *testing.T) {
			r := call(t, http.MethodPut, "/api/auth/password",
				map[string]string{"current_password": testPassword, "new_password": "a-brand-new-password"}, token)
			if msg := r.expect(t, http.StatusUnauthorized).message(t); msg != "invalid access token" {
				t.Errorf("message = %q", msg)
			}
		})
	}
	loginAs(t, e.Email, testPassword)
}

func publishedKey(t *testing.T, kid any) ed25519.PublicKey {
	t.Helper()
	r := call(t, http.MethodGet, "/api/auth/jwks.json", nil, "").expect(t, http.StatusOK)
	var jwks struct {
		Keys []struct {
			Kty, Crv, X, Kid string
		} `json:"keys"`
	}
	if err := json.Unmarshal(r.Body, &jwks); err != nil || len(jwks.Keys) == 0 {
		t.Fatalf("JWKS must be a bare key set, got %s", r.Body)
	}
	for _, k := range jwks.Keys {
		if k.Kid != kid {
			continue
		}
		pub, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil || k.Kty != "OKP" || k.Crv != "Ed25519" || len(pub) != ed25519.PublicKeySize {
			t.Fatalf("unexpected key %+v", k)
		}
		return pub
	}
	t.Fatalf("kid %v is not in the JWKS", kid)
	return nil
}

func splitJWT(t *testing.T, token string) (header, claims map[string]any, signature []byte) {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts", len(parts))
	}
	for i, dst := range []*map[string]any{&header, &claims} {
		raw, err := base64.RawURLEncoding.DecodeString(parts[i])
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			t.Fatal(err)
		}
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	return header, claims, signature
}

func signJWT(t *testing.T, header, claims map[string]any, sign func([]byte) []byte) string {
	t.Helper()
	segment := func(v any) string {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	signingInput := segment(header) + "." + segment(claims)
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sign([]byte(signingInput)))
}

func withAlg(header map[string]any, alg string) map[string]any {
	out := maps.Clone(header)
	out["alg"] = alg
	return out
}

func TestRefreshRotatesWithinSession(t *testing.T) {
	e := registerUser(t)
	first := loginAs(t, e.Email, testPassword)

	var second session
	refresh(t, first.RefreshToken).expect(t, http.StatusOK).decode(t, &second)
	if second.SessionID != first.SessionID || second.RefreshToken == first.RefreshToken {
		t.Fatalf("refresh returned %+v from %+v", second, first)
	}
	if !second.RefreshExpiresAt.Equal(first.RefreshExpiresAt) {
		t.Errorf("refresh moved session expiry from %v to %v", first.RefreshExpiresAt, second.RefreshExpiresAt)
	}
	if claimsOf(t, second.AccessToken)["sid"] != first.SessionID {
		t.Error("refreshed access token is not tied to the same session")
	}

	var third session
	refresh(t, second.RefreshToken).expect(t, http.StatusOK).decode(t, &third)

	var lastSeen, created time.Time
	if err := db.QueryRow(`SELECT last_seen_at, created_at FROM auth.sessions WHERE id = $1`, first.SessionID).Scan(&lastSeen, &created); err != nil {
		t.Fatal(err)
	}
	if !lastSeen.After(created) {
		t.Errorf("last_seen_at %v not bumped past created_at %v", lastSeen, created)
	}
}

func TestRefreshTokenReuseRevokesSession(t *testing.T) {
	e := registerUser(t)
	stolen := loginAs(t, e.Email, testPassword)
	var legit session
	refresh(t, stolen.RefreshToken).expect(t, http.StatusOK).decode(t, &legit)

	refresh(t, stolen.RefreshToken).expect(t, http.StatusUnauthorized)
	refresh(t, legit.RefreshToken).expect(t, http.StatusUnauthorized)
	assertRevoked(t, stolen.SessionID, "reuse")
}

func TestRefreshRejectsBadTokens(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)
	for _, raw := range []string{"garbage", "mprt_nope.secret", s.RefreshToken + "x", strings.SplitN(s.RefreshToken, ".", 2)[0] + ".wrong"} {
		refresh(t, raw).expect(t, http.StatusUnauthorized)
	}
	refresh(t, "").expect(t, http.StatusBadRequest)
	refresh(t, s.RefreshToken).expect(t, http.StatusOK)
}

func TestExpiredSessionCannotRefresh(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)
	if _, err := db.Exec(`UPDATE auth.sessions SET expires_at = now() - interval '1 minute' WHERE id = $1`, s.SessionID); err != nil {
		t.Fatal(err)
	}
	refresh(t, s.RefreshToken).expect(t, http.StatusUnauthorized)
}

func TestLogout(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)
	logout := func(token string) response {
		return call(t, http.MethodPost, "/api/auth/logout", map[string]string{"refresh_token": token}, "")
	}

	logout(s.RefreshToken).expect(t, http.StatusNoContent)
	refresh(t, s.RefreshToken).expect(t, http.StatusUnauthorized)
	logout(s.RefreshToken).expect(t, http.StatusNoContent)
	logout("garbage").expect(t, http.StatusNoContent)
	assertRevoked(t, s.SessionID, "logout")
}

func TestChangePassword(t *testing.T) {
	e := registerUser(t)
	laptop := loginAs(t, e.Email, testPassword)
	phone := loginAs(t, e.Email, testPassword)
	const newPassword = "a-brand-new-password"
	change := func(token, current, next string) response {
		return call(t, http.MethodPut, "/api/auth/password",
			map[string]string{"current_password": current, "new_password": next}, token)
	}

	change("", testPassword, newPassword).expect(t, http.StatusUnauthorized)
	tampered := laptop.AccessToken[:len(laptop.AccessToken)-4] + "AAAA"
	if msg := change(tampered, testPassword, newPassword).expect(t, http.StatusUnauthorized).message(t); msg != "invalid access token" {
		t.Errorf("tampered token message = %q", msg)
	}
	change(laptop.AccessToken, "wrong-password", newPassword).expect(t, http.StatusForbidden)
	change(laptop.AccessToken, testPassword, "short").expect(t, http.StatusBadRequest)

	change(laptop.AccessToken, testPassword, newPassword).expect(t, http.StatusNoContent)
	for _, s := range []session{laptop, phone} {
		refresh(t, s.RefreshToken).expect(t, http.StatusUnauthorized)
		assertRevoked(t, s.SessionID, "password_change")
	}
	call(t, http.MethodPost, "/api/auth/login", map[string]string{"email": e.Email, "password": testPassword}, "").
		expect(t, http.StatusUnauthorized)
	loginAs(t, e.Email, newPassword)
}
