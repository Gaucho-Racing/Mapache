// Package e2e drives a running Mapache stack through its gateway, the way real
// clients do. scripts/e2e.sh brings the stack up and points the suite at it.
package e2e

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	testPassword = "correct-horse-battery"
	userAgent    = "mapache-e2e"
)

var (
	baseURL     = envOr("E2E_BASE_URL", "http://localhost:20310")
	databaseURL = envOr("E2E_DATABASE_URL", "postgres://mapache:mapache@localhost:15432/mapache?sslmode=disable")
	db          *sql.DB
	httpClient  = &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
)

func TestMain(m *testing.M) {
	var err error
	if db, err = sql.Open("pgx", databaseURL); err == nil {
		err = db.Ping()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "e2e: cannot reach database at %s: %v\nRun the suite with scripts/e2e.sh.\n", databaseURL, err)
		os.Exit(1)
	}
	code := m.Run()
	db.Close()
	os.Exit(code)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type response struct {
	Status int
	Header http.Header
	Body   []byte
}

func (r response) location() string { return r.Header.Get("Location") }

// data unwraps the gateway envelope ({"status": ..., "data": ...}) when present.
func (r response) data(t *testing.T) json.RawMessage {
	t.Helper()
	var envelope struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(r.Body, &envelope); err == nil && envelope.Status != "" {
		return envelope.Data
	}
	return r.Body
}

func (r response) decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.data(t), v); err != nil {
		t.Fatalf("decode %s: %v", r.Body, err)
	}
}

func (r response) message(t *testing.T) string {
	t.Helper()
	var body struct {
		Message string `json:"message"`
	}
	r.decode(t, &body)
	return body.Message
}

func (r response) expect(t *testing.T, status int) response {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status = %d, want %d; body: %s", r.Status, status, r.Body)
	}
	return r
}

func do(t *testing.T, method, path, contentType string, body io.Reader, token string) response {
	t.Helper()
	req, err := http.NewRequest(method, baseURL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("User-Agent", userAgent)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{Status: resp.StatusCode, Header: resp.Header, Body: raw}
}

func call(t *testing.T, method, path string, body any, token string) response {
	t.Helper()
	if body == nil {
		return do(t, method, path, "", nil, token)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return do(t, method, path, "application/json", bytes.NewReader(raw), token)
}

func postForm(t *testing.T, path string, form url.Values) response {
	t.Helper()
	return do(t, http.MethodPost, path, "application/x-www-form-urlencoded", strings.NewReader(form.Encode()), "")
}

type entity struct {
	ID         string     `json:"id"`
	Type       string     `json:"type"`
	Email      string     `json:"email"`
	DisabledAt *time.Time `json:"disabled_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

type session struct {
	SessionID        string    `json:"session_id"`
	AccessToken      string    `json:"access_token"`
	TokenType        string    `json:"token_type"`
	ExpiresIn        int64     `json:"expires_in"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

// newEmail is unique per call, so tests can share one database and rerun
// against a stack that was left up.
func newEmail() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "e2e-" + hex.EncodeToString(b) + "@example.com"
}

// registerUser returns an account whose email is already verified. The code
// only ever goes out by email, so tests that need one go through
// registerUnverifiedUser and setVerificationCode instead.
func registerUser(t *testing.T) entity {
	t.Helper()
	e := registerUnverifiedUser(t)
	if _, err := db.Exec(`UPDATE auth.entities SET email_verified_at = now() WHERE id = $1`, e.ID); err != nil {
		t.Fatalf("verify %s: %v", e.ID, err)
	}
	return e
}

func registerUnverifiedUser(t *testing.T) entity {
	t.Helper()
	var e entity
	r := call(t, http.MethodPost, "/api/auth/register", map[string]string{"email": newEmail(), "password": testPassword}, "").
		expect(t, http.StatusCreated)
	assertNoSecrets(t, r)
	r.decode(t, &e)
	return e
}

func loginAs(t *testing.T, email, password string) session {
	t.Helper()
	var s session
	r := call(t, http.MethodPost, "/api/auth/login", map[string]string{"email": email, "password": password}, "").
		expect(t, http.StatusOK)
	assertNoSecrets(t, r)
	r.decode(t, &s)
	return s
}

func refresh(t *testing.T, refreshToken string) response {
	t.Helper()
	r := call(t, http.MethodPost, "/api/auth/refresh", map[string]string{"refresh_token": refreshToken}, "")
	assertNoSecrets(t, r)
	return r
}

func claimsOf(t *testing.T, token string) map[string]any {
	t.Helper()
	_, claims, _ := splitJWT(t, token)
	return claims
}

// assertNoSecrets guards against password hashes or stored refresh token
// hashes ever being serialized into an auth response. Only field names are
// checked for "hash", since random token values can contain it.
func assertNoSecrets(t *testing.T, r response) {
	t.Helper()
	if strings.Contains(string(r.Body), "$argon2") {
		t.Fatalf("response leaks a password hash: %s", r.Body)
	}
	var body any
	if err := json.Unmarshal(r.Body, &body); err != nil {
		t.Fatalf("response is not JSON: %v: %s", err, r.Body)
	}
	if key := hashField(body); key != "" {
		t.Fatalf("response leaks field %q: %s", key, r.Body)
	}
}

func hashField(v any) string {
	switch v := v.(type) {
	case map[string]any:
		for key, value := range v {
			if strings.Contains(strings.ToLower(key), "hash") {
				return key
			}
			if found := hashField(value); found != "" {
				return found
			}
		}
	case []any:
		for _, value := range v {
			if found := hashField(value); found != "" {
				return found
			}
		}
	}
	return ""
}

func revokedReason(t *testing.T, sessionID string) string {
	t.Helper()
	var reason sql.NullString
	if err := db.QueryRow(`SELECT revoked_reason FROM auth.sessions WHERE id = $1`, sessionID).Scan(&reason); err != nil {
		t.Fatalf("load session %s: %v", sessionID, err)
	}
	return reason.String
}

func countEvents(t *testing.T, where string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM auth.auth_events WHERE `+where, args...).Scan(&n); err != nil {
		t.Fatalf("count events: %v", err)
	}
	return n
}

func assertRevoked(t *testing.T, sessionID, reason string) {
	t.Helper()
	if got := revokedReason(t, sessionID); got != reason {
		t.Errorf("session %s revoked_reason = %q, want %q", sessionID, got, reason)
	}
	if n := countEvents(t, `session_id = $1 AND event = 'session_revoked' AND reason = $2`, sessionID, reason); n != 1 {
		t.Errorf("session %s has %d session_revoked/%s events, want 1", sessionID, n, reason)
	}
}

func schemaVersion(t *testing.T) int64 {
	t.Helper()
	var v int64
	if err := db.QueryRow(`SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied`).Scan(&v); err != nil {
		t.Fatalf("read schema version: %v", err)
	}
	return v
}
