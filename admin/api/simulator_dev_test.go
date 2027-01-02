//go:build devsim

package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gaucho-racing/mapache/admin/config"
	"github.com/gaucho-racing/mapache/pkg/buildinfo"
	"github.com/gin-gonic/gin"
)

func TestSimulatorDevelopmentBuild(t *testing.T) {
	env, commit, version := config.Env, buildinfo.Commit, buildinfo.Version
	defer func() { config.Env, buildinfo.Commit, buildinfo.Version = env, commit, version }()
	config.Env = "DEV"
	if !simulatorEnabled() {
		t.Fatal("simulator missing from local development build")
	}
	buildinfo.Commit = "abcdef012345"
	for _, v := range []string{"", "v1.0.0"} {
		buildinfo.Version = v
		if simulatorEnabled() {
			t.Fatal("simulator enabled for a staging or release build")
		}
	}
}

func TestSimulatorForm(t *testing.T) {
	form := url.Values{"scenario": {"query"}, "mode": {"history"}, "days": {"2"}, "hz": {"20"}, "duration": {"132s"}, "offset": {"1h"}}
	parse := func() *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/simulator/start", strings.NewReader(form.Encode()))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return c
	}
	o, err := simulationOptions(parse())
	if err != nil || o.Scenario != "query" || o.Hz != 20 || o.Duration != 132*time.Second || o.Days != 2 || o.Offset != time.Hour {
		t.Fatalf("historical options %+v, %v", o, err)
	}
	form.Set("days", "0")
	if _, err := simulationOptions(parse()); err == nil {
		t.Fatal("invalid historical settings would start a live stream")
	}
	form.Set("mode", "live")
	o, err = simulationOptions(parse())
	if err != nil || o.Days != 0 || o.Offset != 0 {
		t.Fatalf("live stream inherited history options %+v, %v", o, err)
	}
}
