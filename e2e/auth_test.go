package e2e

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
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
	s := loginAs(t, e.Email, testPassword)

	if s.TokenType != "Bearer" || !strings.HasPrefix(s.SessionID, "ses_") || !strings.HasPrefix(s.RefreshToken, "mprt_") {
		t.Fatalf("session = %+v", s)
	}
	if d := s.ExpiresAt.Sub(before); d < 14*time.Minute || d > 16*time.Minute {
		t.Errorf("access token lifetime = %v, want about 15m", d)
	}
	if d := s.RefreshExpiresAt.Sub(before); d < 7*24*time.Hour-time.Minute || d > 7*24*time.Hour+time.Minute {
		t.Errorf("session lifetime = %v, want about 7d", d)
	}

	claims := claimsOf(t, s.AccessToken)
	want := map[string]any{"sub": e.ID, "type": "user", "sid": s.SessionID, "iss": "mapache-auth"}
	for k, v := range want {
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

	r := call(t, http.MethodGet, "/api/auth/jwks.json", nil, "").expect(t, http.StatusOK)
	var jwks struct {
		Keys []struct {
			Kty, Crv, X, Kid, Alg string
		} `json:"keys"`
	}
	if err := json.Unmarshal(r.Body, &jwks); err != nil || len(jwks.Keys) == 0 {
		t.Fatalf("JWKS must be a bare key set, got %s", r.Body)
	}

	parts := strings.Split(s.AccessToken, ".")
	rawHeader, _ := base64.RawURLEncoding.DecodeString(parts[0])
	var header struct{ Alg, Kid string }
	if err := json.Unmarshal(rawHeader, &header); err != nil {
		t.Fatal(err)
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range jwks.Keys {
		if k.Kid != header.Kid {
			continue
		}
		pub, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil || k.Kty != "OKP" || k.Crv != "Ed25519" || header.Alg != "EdDSA" {
			t.Fatalf("unexpected key %+v for header %+v", k, header)
		}
		if !ed25519.Verify(pub, []byte(parts[0]+"."+parts[1]), signature) {
			t.Fatal("access token signature does not verify against the published key")
		}
		return
	}
	t.Fatalf("kid %q is not in the JWKS", header.Kid)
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
