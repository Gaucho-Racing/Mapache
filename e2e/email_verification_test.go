package e2e

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// setVerificationCode replaces the hash of the entity's newest code, since the
// real code only goes out by email.
func setVerificationCode(t *testing.T, entityID, code string) {
	t.Helper()
	var id string
	if err := db.QueryRow(`SELECT id FROM auth.email_verifications WHERE entity_id = $1 ORDER BY created_at DESC LIMIT 1`, entityID).Scan(&id); err != nil {
		t.Fatalf("load code for %s: %v", entityID, err)
	}
	sum := sha256.Sum256([]byte(id + ":" + code))
	if _, err := db.Exec(`UPDATE auth.email_verifications SET code_hash = $1 WHERE id = $2`, sum[:], id); err != nil {
		t.Fatalf("set code for %s: %v", entityID, err)
	}
}

func emailVerifiedClaim(t *testing.T, token string) bool {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("access token is not a JWT: %q", token)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode token payload: %v", err)
	}
	var claims struct {
		EmailVerified bool `json:"email_verified"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatalf("parse token claims: %v", err)
	}
	return claims.EmailVerified
}

func TestEmailVerification(t *testing.T) {
	e := registerUnverifiedUser(t)
	s := loginAs(t, e.Email, testPassword)
	if emailVerifiedClaim(t, s.AccessToken) {
		t.Fatal("unverified account got an email_verified token")
	}

	r := call(t, http.MethodGet, "/api/core/users/@me", nil, s.AccessToken).expect(t, http.StatusForbidden)
	if !strings.Contains(string(r.Body), "email_unverified") {
		t.Errorf("core refusal does not say email_unverified: %s", r.Body)
	}

	call(t, http.MethodPost, "/api/auth/email/verification/confirm", map[string]string{"code": "000000"}, s.AccessToken).
		expect(t, http.StatusGone)

	var sent struct {
		Email       string    `json:"email"`
		ExpiresAt   time.Time `json:"expires_at"`
		ResendAfter time.Time `json:"resend_after"`
	}
	call(t, http.MethodPost, "/api/auth/email/verification", nil, s.AccessToken).expect(t, http.StatusOK).decode(t, &sent)
	if !strings.EqualFold(sent.Email, e.Email) || time.Until(sent.ExpiresAt) < 9*time.Minute || time.Until(sent.ResendAfter) < 50*time.Second {
		t.Errorf("verification sent = %+v", sent)
	}

	tooSoon := call(t, http.MethodPost, "/api/auth/email/verification", nil, s.AccessToken).expect(t, http.StatusTooManyRequests)
	if tooSoon.Header.Get("Retry-After") == "" {
		t.Error("resend refusal has no Retry-After")
	}

	setVerificationCode(t, e.ID, "246810")
	call(t, http.MethodPost, "/api/auth/email/verification/confirm", map[string]string{"code": "135791"}, s.AccessToken).
		expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, "/api/auth/email/verification/confirm", map[string]string{"code": "246810"}, "").
		expect(t, http.StatusUnauthorized)
	call(t, http.MethodPost, "/api/auth/email/verification/confirm", map[string]string{"code": "246810"}, s.AccessToken).
		expect(t, http.StatusNoContent)

	call(t, http.MethodPost, "/api/auth/email/verification/confirm", map[string]string{"code": "246810"}, s.AccessToken).
		expect(t, http.StatusConflict)
	call(t, http.MethodPost, "/api/auth/email/verification", nil, s.AccessToken).expect(t, http.StatusConflict)

	var refreshed session
	refresh(t, s.RefreshToken).expect(t, http.StatusOK).decode(t, &refreshed)
	if !emailVerifiedClaim(t, refreshed.AccessToken) {
		t.Fatal("refreshed token after verifying is not email_verified")
	}
	call(t, http.MethodGet, "/api/core/users/@me", nil, refreshed.AccessToken).expect(t, http.StatusOK)

	if !emailVerifiedClaim(t, loginAs(t, e.Email, testPassword).AccessToken) {
		t.Error("new login after verifying is not email_verified")
	}
}

func TestEmailVerificationAttemptLimit(t *testing.T) {
	e := registerUnverifiedUser(t)
	s := loginAs(t, e.Email, testPassword)
	call(t, http.MethodPost, "/api/auth/email/verification", nil, s.AccessToken).expect(t, http.StatusOK)
	setVerificationCode(t, e.ID, "112233")

	for range 4 {
		call(t, http.MethodPost, "/api/auth/email/verification/confirm", map[string]string{"code": "999999"}, s.AccessToken).
			expect(t, http.StatusBadRequest)
	}
	call(t, http.MethodPost, "/api/auth/email/verification/confirm", map[string]string{"code": "999999"}, s.AccessToken).
		expect(t, http.StatusTooManyRequests)
	call(t, http.MethodPost, "/api/auth/email/verification/confirm", map[string]string{"code": "112233"}, s.AccessToken).
		expect(t, http.StatusTooManyRequests)

	var verified bool
	if err := db.QueryRow(`SELECT email_verified_at IS NOT NULL FROM auth.entities WHERE id = $1`, e.ID).Scan(&verified); err != nil {
		t.Fatal(err)
	}
	if verified {
		t.Error("account was verified after the attempt limit")
	}
}

func TestUnverifiedUserCannotReadIngest(t *testing.T) {
	owner := newUser(t)
	org := createOrg(t, owner)
	e := registerUnverifiedUser(t)
	s := loginAs(t, e.Email, testPassword)
	call(t, http.MethodGet, "/api/ingest/orgs/"+org.ID+"/activity?range=1h", nil, s.AccessToken).expect(t, http.StatusForbidden)
}
