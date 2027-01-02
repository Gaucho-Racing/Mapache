package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gaucho-racing/mapache/admin/config"
	"github.com/gin-gonic/gin"
)

func TestSimulatorHiddenOutsideDevelopment(t *testing.T) {
	prev := config.Env
	defer func() { config.Env = prev }()
	for _, env := range []string{"", "PROD", "STAGING"} {
		config.Env = env
		router := gin.New()
		registerSimulator(router.Group("/"))
		if simulatorEnabled() || len(router.Routes()) != 0 {
			t.Fatalf("simulator enabled in %q", env)
		}
	}
}

func TestSimulatorRoutes(t *testing.T) {
	env, clientID := config.Env, config.GoogleClientID
	defer func() { config.Env, config.GoogleClientID = env, clientID }()
	config.Env, config.GoogleClientID = "DEV", ""
	router := InitializeRouter()
	InitializeRoutes(router)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/simulator/status", nil))
	if !simulatorEnabled() {
		if res.Code != http.StatusNotFound {
			t.Fatalf("simulator route in regular build: %d", res.Code)
		}
		return
	}
	if res.Code != http.StatusOK || res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status response %d: %s", res.Code, res.Body.String())
	}
	for _, path := range []string{"/simulator/start", "/simulator/stop", "/simulator/check"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusForbidden {
			t.Fatalf("cross-site %s returned %d", path, res.Code)
		}
	}
}
