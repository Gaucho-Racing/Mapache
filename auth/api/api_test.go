package api

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gaucho-racing/mapache/auth/internal/testdb"
	"github.com/gaucho-racing/mapache/auth/service"
	"github.com/gaucho-racing/mapache/auth/token"
)

func newTestServer(t *testing.T, schemaVersion int64) *httptest.Server {
	t.Helper()
	db := testdb.New(t)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := service.New(db, token.NewSigner(key, 15*time.Minute), log)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateUser(context.Background(), "driver@gauchoracing.com", "Test Driver", "hunter2-but-longer"); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(svc, sqlDB, log, 0, schemaVersion).Handler())
	t.Cleanup(srv.Close)
	return srv
}

func do(t *testing.T, srv *httptest.Server, method, path, bearer string, body any) (*http.Response, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, srv.URL+path, r)
	if err != nil {
		t.Fatal(err)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("%s %s: decode body: %v", method, path, err)
		}
	}
	return resp, out
}

func TestSessionLifecycle(t *testing.T) {
	srv := newTestServer(t, 2)

	resp, body := do(t, srv, "POST", "/auth/login", "", map[string]string{"email": "driver@gauchoracing.com", "password": "nope-nope-nope"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad login status = %d, want 401", resp.StatusCode)
	}

	resp, body = do(t, srv, "POST", "/auth/login", "", map[string]string{"email": "driver@gauchoracing.com", "password": "hunter2-but-longer"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, body %v", resp.StatusCode, body)
	}
	if resp.Header.Get("Cache-Control") != "no-store" || body["token_type"] != "Bearer" || body["expires_in"] != float64(900) {
		t.Fatalf("unexpected login response %v", body)
	}
	access, refresh := body["access_token"].(string), body["refresh_token"].(string)

	resp, body = do(t, srv, "GET", "/auth/me", access, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me status = %d, body %v", resp.StatusCode, body)
	}
	if user := body["user"].(map[string]any); user["email"] != "driver@gauchoracing.com" {
		t.Fatalf("me = %v", body)
	}

	if resp, _ = do(t, srv, "GET", "/auth/me", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me without token = %d, want 401", resp.StatusCode)
	}
	if resp, _ = do(t, srv, "GET", "/auth/me", access+"x", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me with bad token = %d, want 401", resp.StatusCode)
	}

	resp, body = do(t, srv, "POST", "/auth/refresh", "", map[string]string{"refresh_token": refresh})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("refresh status = %d, body %v", resp.StatusCode, body)
	}
	rotated := body["refresh_token"].(string)

	if resp, _ = do(t, srv, "POST", "/auth/logout", "", map[string]string{"refresh_token": rotated}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204", resp.StatusCode)
	}
	if resp, _ = do(t, srv, "POST", "/auth/refresh", "", map[string]string{"refresh_token": rotated}); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("refresh after logout = %d, want 401", resp.StatusCode)
	}
}

func TestJWKS(t *testing.T) {
	srv := newTestServer(t, 2)
	resp, body := do(t, srv, "GET", "/auth/jwks.json", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	keys := body["keys"].([]any)
	if len(keys) != 1 || keys[0].(map[string]any)["crv"] != "Ed25519" {
		t.Fatalf("jwks = %v", body)
	}
}

func TestReadinessTracksSchemaVersion(t *testing.T) {
	if resp, _ := do(t, newTestServer(t, 2), "GET", "/readyz", "", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("readyz at current schema = %d, want 200", resp.StatusCode)
	}
	if resp, _ := do(t, newTestServer(t, 999), "GET", "/readyz", "", nil); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("readyz behind schema = %d, want 503", resp.StatusCode)
	}
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		name string
		xff  []string
		hops int
		want string
	}{
		{"no proxy ignores header", []string{"1.1.1.1"}, 0, "192.0.2.1"},
		{"one hop takes rightmost", []string{"6.6.6.6, 1.1.1.1"}, 1, "1.1.1.1"},
		{"two hops across headers", []string{"6.6.6.6, 1.1.1.1", "10.0.0.2"}, 2, "1.1.1.1"},
		{"too few entries falls back", []string{"1.1.1.1"}, 2, "192.0.2.1"},
		{"garbage falls back", []string{"not-an-ip"}, 1, "192.0.2.1"},
	}
	for _, tc := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "192.0.2.1:5555"
		for _, v := range tc.xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := clientIP(r, tc.hops); got != tc.want {
			t.Errorf("%s: clientIP = %q, want %q", tc.name, got, tc.want)
		}
	}
}
