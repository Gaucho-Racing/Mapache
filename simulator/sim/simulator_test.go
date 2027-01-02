package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const tick = 100 * time.Millisecond

func TestDrivingModel(t *testing.T) {
	start := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	var first, prev map[string]float64
	var braking, regen, accelerating bool
	for elapsed := time.Duration(0); elapsed <= 66*time.Second; elapsed += tick {
		var b batch
		b.sample(start.Add(elapsed), elapsed, drive{period: tick, lap: queryLap})
		values := map[string]float64{}
		for _, r := range b.Signals {
			if r.TS != start.Add(elapsed).UnixMicro() || math.IsNaN(r.Value) || math.IsInf(r.Value, 0) {
				t.Fatalf("bad reading %+v", r)
			}
			values[r.Name] = r.Value
		}
		if len(values) != 11 || len(b.Signals) != 11 {
			t.Fatalf("expected 11 distinct signals: %v", values)
		}
		throttle, brake := values["vdm.throttle"], values["vdm.brake"]
		if throttle*brake != 0 || throttle < 0 || brake < 0 || throttle > 100 || brake > 100 {
			t.Fatal("invalid pedals", throttle, brake)
		}
		braking = braking || brake > 0
		accelerating = accelerating || throttle > 0
		regen = regen || (brake > 0 && values["bcu.pack_current"] < 0)
		if prev == nil {
			first = values
		} else {
			north := (values["phone.gps.latitude"] - prev["phone.gps.latitude"]) * 111320
			east := (values["phone.gps.longitude"] - prev["phone.gps.longitude"]) * 111320 * math.Cos(34.415*math.Pi/180)
			speed := math.Hypot(east, north) / tick.Seconds()
			mean := (values["phone.gps.speed"] + prev["phone.gps.speed"]) / 2
			if math.Abs(speed-mean) > 0.2 {
				t.Fatalf("GPS implies %.2f m/s, reported %.2f", speed, mean)
			}
		}
		prev = values
	}
	if !braking || !accelerating || !regen {
		t.Fatal("lap missing braking, acceleration or regeneration")
	}
	for _, name := range []string{"phone.gps.latitude", "phone.gps.longitude", "phone.gps.speed"} {
		if first[name] != prev[name] {
			t.Fatalf("lap did not close for %s", name)
		}
	}
}

func TestHistory(t *testing.T) {
	end := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	var uploads []batch
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/ingest/signals" || r.Header.Get("Authorization") != "Bearer device" {
			t.Errorf("wrong upload request %s %s", r.Method, r.URL)
		}
		var b batch
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			t.Error(err)
		}
		uploads = append(uploads, b)
		fmt.Fprintf(w, `{"data":{"accepted":%d,"rejected":0}}`, len(b.Signals))
	}))
	defer s.Close()
	if err := history(t.Context(), gateway{s.URL, "device"}, end, Options{Days: 3, Duration: time.Minute, Hz: 10}); err != nil {
		t.Fatal(err)
	}
	if len(uploads) != 3 {
		t.Fatalf("got %d uploads", len(uploads))
	}
	for i, b := range uploads {
		wantEnd := end.AddDate(0, 0, i-2)
		if len(b.Signals) != 6600 || b.Signals[0].TS != wantEnd.Add(-time.Minute).UnixMicro() ||
			b.Signals[len(b.Signals)-1].TS != wantEnd.Add(-tick).UnixMicro() {
			t.Fatalf("incorrect window for upload %d", i)
		}
	}
}

func TestHistoryDetectsPartialRejection(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":{"accepted":10,"rejected":1,"errors":[{"index":0,"error":"bad name"}]}}`)
	}))
	defer s.Close()
	err := history(t.Context(), gateway{s.URL, "device"}, time.Now(), Options{Days: 1, Duration: tick, Hz: 10})
	if err == nil || !strings.Contains(err.Error(), "bad name") {
		t.Fatalf("expected row error, got %v", err)
	}
}

func TestProvisionReusesKey(t *testing.T) {
	const org = "/api/core/orgs/org_1"
	const key = "mpk_1.test"
	connected := false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/auth/login":
			fmt.Fprint(w, `{"data":{"access_token":"owner","refresh_token":"refresh"}}`)
		case "POST /api/auth/logout":
			w.WriteHeader(204)
		case "GET /api/core/orgs":
			fmt.Fprint(w, `{"data":[{"id":"org_1","slug":"mapache-development"}]}`)
		case "GET " + org + "/vehicles":
			fmt.Fprintf(w, `{"data":[{"id":"veh_1","slug":"gr26-sim","description":%q}]}`, legacyDescription)
		case "GET " + org + "/devices":
			connections := "[]"
			if connected {
				connections = `[{"vehicle_id":"veh_1","key":{"id":"mpk_1"}}]`
			}
			fmt.Fprintf(w, `{"data":[{"id":"ent_1","kind":"custom","name":%q,"connections":%s}]}`, deviceName, connections)
		case "PUT " + org + "/vehicles/veh_1/devices/ent_1":
			if connected || r.Header.Get("Authorization") != "Bearer owner" {
				t.Error("unexpected connection request")
			}
			connected = true
			fmt.Fprintf(w, `{"data":{"api_key":%q}}`, key)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	file := filepath.Join(t.TempDir(), "private", "dev.key")
	dest := target{vehicleSlug, "GR26 Simulator", deviceName, file, false}
	var got string
	use := func(c connection) error { got = c.key; return nil }
	for range 2 {
		err := provision(t.Context(), s.URL, dest, use)
		if err != nil || got != key {
			t.Fatalf("provision failed: %v", err)
		}
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0077 != 0 {
		t.Error("device key readable by other users")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := provision(t.Context(), s.URL, dest, use); err == nil {
		t.Fatal("silently replaced a missing key")
	}
}

func TestLocalCredentialsCannotFollowRedirect(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth/login" {
			t.Error("followed redirect")
		}
		http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
	}))
	defer s.Close()
	if err := provision(context.Background(), s.URL, target{}, nil); err == nil {
		t.Error("expected redirect to fail")
	}
}

func TestReservedSlugCollision(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/core/orgs/org/vehicles" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusConflict)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"veh_existing","slug":"gr26-sim","description":"My own vehicle"}]}`)
	}))
	defer s.Close()
	_, err := (gateway{base: s.URL}).ensureLogger(t.Context(), "org", target{slug: vehicleSlug, logger: deviceName})
	if err == nil {
		t.Error("adopted an unrelated vehicle")
	}
}
