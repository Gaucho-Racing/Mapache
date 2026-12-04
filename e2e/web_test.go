package e2e

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

func TestWebServesApp(t *testing.T) {
	index := call(t, http.MethodGet, "/", nil, "").expect(t, http.StatusOK)
	if !strings.Contains(string(index.Body), "<title>Mapache</title>") || !strings.Contains(string(index.Body), `<div id="root">`) {
		t.Fatalf("/ does not serve the web app: %s", index.Body)
	}
	if cc := index.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("index.html Cache-Control = %q, want no-cache", cc)
	}

	deep := call(t, http.MethodGet, "/sessions/some/deep/link", nil, "").expect(t, http.StatusOK)
	if string(deep.Body) != string(index.Body) {
		t.Error("client-side routes do not fall back to index.html")
	}

	asset := regexp.MustCompile(`/assets/[^"]+\.js`).FindString(string(index.Body))
	if asset == "" {
		t.Fatal("index.html references no script asset")
	}
	r := call(t, http.MethodGet, asset, nil, "").expect(t, http.StatusOK)
	if cc := r.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("asset Cache-Control = %q, want immutable", cc)
	}
	call(t, http.MethodGet, "/assets/missing.js", nil, "").expect(t, http.StatusNotFound)

	if ct := call(t, http.MethodGet, "/api/auth/ping", nil, "").expect(t, http.StatusOK).Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("/api/auth/ping is shadowed by the web app (Content-Type %q)", ct)
	}
}
