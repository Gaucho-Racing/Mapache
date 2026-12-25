package e2e

import (
	"database/sql"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestAdminPages(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)

	pages := []struct {
		path string
		want string
	}{
		{"/admin/", "Overview"},
		{"/admin/", "env-banner-development"},
		{"/admin/entities?q=" + url.QueryEscape(e.Email), e.ID},
		{"/admin/entities/" + e.ID, e.Email},
		{"/admin/sessions?entity=" + e.ID, s.SessionID},
		{"/admin/sessions/" + s.SessionID, "login_succeeded"},
		{"/admin/events?entity=" + e.ID, "login_succeeded"},
		{"/admin/databases", "ClickHouse"},
		{"/admin/databases/postgres", "password_credentials"},
		{"/admin/databases/postgres/tables/auth/entities", "citext"},
		{"/admin/databases/postgres/tables/auth/entities", "auth.sessions"},
		{"/admin/databases/postgres/tables/auth/sessions", "auth.entities"},
		{"/admin/databases/postgres/migrations", "00002_create_sessions.sql"},
		{"/admin/databases/postgres/migrations/2", "DROP TABLE auth.sessions"},
		{"/admin/databases", "26.8"},
		{"/admin/databases/clickhouse", "ReplacingMergeTree"},
		{"/admin/databases/clickhouse/tables/signal", "org_id, vehicle_id, name, ts"},
		{"/admin/databases/clickhouse/tables/signal", "Gorilla"},
		{"/admin/databases/clickhouse/migrations", "00001_create_signal.sql"},
		{"/admin/databases/clickhouse/migrations/1", "DROP TABLE signal"},
		{"/admin/tokens", "Paste an access token"},
	}
	for _, p := range pages {
		t.Run(p.path, func(t *testing.T) {
			r := call(t, http.MethodGet, p.path, nil, "").expect(t, http.StatusOK)
			if !strings.Contains(string(r.Body), p.want) {
				t.Errorf("page does not mention %q", p.want)
			}
		})
	}

	call(t, http.MethodGet, "/admin", nil, "").expect(t, http.StatusOK)
	call(t, http.MethodGet, "/admin/entities/ent_missing", nil, "").expect(t, http.StatusNotFound)
	call(t, http.MethodGet, "/admin/databases/postgres/tables/auth/missing", nil, "").expect(t, http.StatusNotFound)
	call(t, http.MethodGet, "/admin/databases/postgres/migrations/999", nil, "").expect(t, http.StatusNotFound)
	call(t, http.MethodGet, "/admin/databases/clickhouse/tables/missing", nil, "").expect(t, http.StatusNotFound)
	call(t, http.MethodGet, "/admin/databases/clickhouse/migrations/999", nil, "").expect(t, http.StatusNotFound)
}

func TestAdminDisableAccount(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)

	postForm(t, "/admin/entities/"+e.ID+"/disable", nil).expect(t, http.StatusSeeOther)
	r := call(t, http.MethodPost, "/api/auth/login", map[string]string{"email": e.Email, "password": testPassword}, "").
		expect(t, http.StatusForbidden)
	if msg := r.message(t); msg != "account is disabled" {
		t.Errorf("disabled login message = %q", msg)
	}
	refresh(t, s.RefreshToken).expect(t, http.StatusUnauthorized)
	assertRevoked(t, s.SessionID, "disabled")

	postForm(t, "/admin/entities/"+e.ID+"/enable", nil).expect(t, http.StatusSeeOther)
	loginAs(t, e.Email, testPassword)
}

func TestAdminRevokeSession(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)

	r := postForm(t, "/admin/sessions/"+s.SessionID+"/revoke?return=//evil.example/", nil).expect(t, http.StatusSeeOther)
	if loc := r.location(); !strings.HasSuffix(loc, "/admin/sessions/"+s.SessionID) {
		t.Errorf("revoke redirected to %q, want the session page", loc)
	}
	refresh(t, s.RefreshToken).expect(t, http.StatusUnauthorized)
	assertRevoked(t, s.SessionID, "admin")
}

func TestAdminTokenInspector(t *testing.T) {
	e := registerUser(t)
	s := loginAs(t, e.Email, testPassword)
	inspect := func(token string) string {
		return string(postForm(t, "/admin/tokens", url.Values{"token": {token}}).expect(t, http.StatusOK).Body)
	}

	if page := inspect("Bearer " + s.AccessToken); !strings.Contains(page, "Valid: auth would accept") || !strings.Contains(page, s.SessionID) {
		t.Error("valid token not reported as valid with its session")
	}
	header, claims, signature := splitJWT(t, s.AccessToken)
	header["typ"] = "JWT"
	if page := inspect(signJWT(t, header, claims, func([]byte) []byte { return signature })); !strings.Contains(page, "typ is &#34;JWT&#34;, want &#34;at&#43;jwt&#34;") {
		t.Error("inspector does not flag a token without the at+jwt type")
	}
	tampered := s.AccessToken[:len(s.AccessToken)-4] + "AAAA"
	if page := inspect(tampered); !strings.Contains(page, "Invalid: auth would reject") {
		t.Error("tampered token not reported as invalid")
	}
	if page := inspect("not.a.jwt"); !strings.Contains(page, "Not a decodable JWT") {
		t.Error("garbage not reported as undecodable")
	}
}

func TestAdminMigrations(t *testing.T) {
	latest := schemaVersion(t)
	if latest < 1 {
		t.Fatalf("schema version = %d, want migrations applied", latest)
	}
	run := func(action string, version, from int64) response {
		return postForm(t, "/admin/databases/postgres/migrations/run", url.Values{
			"action": {action}, "version": {strconv.FormatInt(version, 10)}, "from": {strconv.FormatInt(from, 10)},
		})
	}
	plan := func(query string) response {
		return call(t, http.MethodGet, "/admin/databases/postgres/migrations/plan?"+query, nil, "")
	}
	t.Cleanup(func() {
		if v := schemaVersion(t); v < latest {
			run("up", 0, v)
		}
	})

	page := string(plan("action=down").expect(t, http.StatusOK).Body)
	if !strings.Contains(page, "DROP ") {
		t.Error("down plan does not preview the down SQL")
	}
	run("down", 0, latest-1).expect(t, http.StatusConflict)
	if v := schemaVersion(t); v != latest {
		t.Fatalf("stale plan changed the schema to %d", v)
	}

	// Step down until auth's required migration is rolled back and its ping reports the schema is behind.
	behind := latest
	for {
		run("down", 0, behind).expect(t, http.StatusOK)
		behind--
		if v := schemaVersion(t); v != behind {
			t.Fatalf("schema version after down = %d, want %d", v, behind)
		}
		if call(t, http.MethodGet, "/api/auth/ping", nil, "").Status == http.StatusServiceUnavailable {
			break
		}
		if behind == 0 {
			t.Fatal("auth ping never reported the schema as behind")
		}
	}
	call(t, http.MethodGet, "/admin/ping", nil, "").expect(t, http.StatusOK)
	if page := string(call(t, http.MethodGet, "/admin/databases", nil, "").expect(t, http.StatusOK).Body); !strings.Contains(page, "apply the pending migrations") {
		t.Error("admin does not warn that the schema is behind")
	}

	plan("action=up-to&version=999").expect(t, http.StatusBadRequest)
	plan("action=sideways").expect(t, http.StatusBadRequest)
	if page := string(plan("action=up-to&version="+strconv.FormatInt(latest, 10)).expect(t, http.StatusOK).Body); !strings.Contains(page, "CREATE TABLE auth.email_verifications") {
		t.Error("up-to plan does not preview the up SQL")
	}
	run("up-to", latest, behind).expect(t, http.StatusOK)
	if v := schemaVersion(t); v != latest {
		t.Fatalf("schema version after up-to = %d, want %d", v, latest)
	}
	call(t, http.MethodGet, "/api/auth/ping", nil, "").expect(t, http.StatusOK)
	if page := string(plan("action=up").expect(t, http.StatusOK).Body); !strings.Contains(page, "Nothing to do") {
		t.Error("up plan with nothing pending is not empty")
	}
}

func TestAdminClickHouseMigrations(t *testing.T) {
	run := func(action string, from int64) response {
		return postForm(t, "/admin/databases/clickhouse/migrations/run", url.Values{
			"action": {action}, "version": {"0"}, "from": {strconv.FormatInt(from, 10)},
		})
	}
	summary := func() string {
		return string(call(t, http.MethodGet, "/admin/databases/clickhouse/migrations", nil, "").expect(t, http.StatusOK).Body)
	}
	if !strings.Contains(summary(), "Version 2 of 2") {
		t.Fatal("clickhouse migrations are not applied")
	}
	t.Cleanup(func() {
		if !strings.Contains(summary(), "Version 2 of 2") {
			run("up", 1)
		}
	})

	page := string(call(t, http.MethodGet, "/admin/databases/clickhouse/migrations/plan?action=down", nil, "").expect(t, http.StatusOK).Body)
	if !strings.Contains(page, "against ClickHouse") || !strings.Contains(page, "DROP TABLE ingest_activity") {
		t.Error("down plan does not preview the ClickHouse down SQL")
	}
	run("down", 1).expect(t, http.StatusConflict)
	run("down", 2).expect(t, http.StatusOK)
	if !strings.Contains(summary(), "Version 1 of 2") {
		t.Fatal("clickhouse schema was not rolled back")
	}
	if page := string(call(t, http.MethodGet, "/admin/", nil, "").expect(t, http.StatusOK).Body); !strings.Contains(page, "The ClickHouse schema is at version 1") {
		t.Error("admin does not warn that the ClickHouse schema is behind")
	}
	call(t, http.MethodGet, "/admin/databases/clickhouse/tables/ingest_activity", nil, "").expect(t, http.StatusNotFound)

	run("up", 1).expect(t, http.StatusOK)
	if !strings.Contains(summary(), "Version 2 of 2") {
		t.Fatal("clickhouse schema was not reapplied")
	}
}

func TestAdminOrganizationPages(t *testing.T) {
	owner := newUser(t)
	call(t, http.MethodPut, "/api/core/users/@me", map[string]string{"first_name": "Priya", "last_name": "Shah"}, owner.Token).
		expect(t, http.StatusOK)
	o := createOrg(t, owner)
	colleague := join(t, o, owner, rolesOf(t, o, owner)["Admin"].ID)
	pendingEmail := newEmail()
	invite(t, o, owner, pendingEmail)
	code := createInviteCode(t, o, owner, map[string]any{"role_ids": []string{rolesOf(t, o, owner)["Member"].ID}, "max_uses": 5})
	car := createVehicle(t, o, owner, "GR26", "gr26")

	pages := []struct {
		path string
		want []string
	}{
		{"/admin/", []string{"Organizations"}},
		{"/admin/orgs?q=" + o.Slug, []string{o.ID, "E2E Racing", owner.Email}},
		{"/admin/orgs/" + o.ID, []string{o.Slug, owner.Email, colleague.Email, "Priya Shah", "members.invite", "all permissions", pendingEmail, "pending", "accepted", code.Code, "0 / 5", car.ID}},
		{"/admin/entities/" + owner.ID, []string{"Priya Shah", o.ID, "Owner"}},
		{"/admin/entities/" + colleague.ID, []string{"No profile saved yet", "Admin"}},
		{"/admin/entities?q=Priya", []string{owner.ID}},
		{"/admin/databases/postgres/tables/core/memberships", []string{"core.organizations", "/admin/orgs/"}},
	}
	for _, p := range pages {
		t.Run(p.path, func(t *testing.T) {
			body := string(call(t, http.MethodGet, p.path, nil, "").expect(t, http.StatusOK).Body)
			for _, want := range p.want {
				if !strings.Contains(body, want) {
					t.Errorf("page does not mention %q", want)
				}
			}
		})
	}
	call(t, http.MethodGet, "/admin/orgs/org_missing", nil, "").expect(t, http.StatusNotFound)
}

func TestAdminDevices(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")
	d := createDevice(t, o, owner, "Admin logger")
	c := connect(t, o, v, d, owner)
	deviceToken(t, c.APIKey)

	pages := []struct {
		path string
		want string
	}{
		{"/admin/", "Devices"},
		{"/admin/entities?type=device&q=" + url.QueryEscape("Admin logger"), d.ID},
		{"/admin/entities/" + d.ID, "Admin logger"},
		{"/admin/entities/" + d.ID, c.Connection.Key.ID},
		{"/admin/entities/" + d.ID, o.Name},
		{"/admin/orgs/" + o.ID, d.ID},
	}
	for _, p := range pages {
		r := call(t, http.MethodGet, p.path, nil, "").expect(t, http.StatusOK)
		if !strings.Contains(string(r.Body), p.want) {
			t.Errorf("%s does not mention %q", p.path, p.want)
		}
	}
	if r := call(t, http.MethodGet, "/admin/entities?type=user&q="+url.QueryEscape("Admin logger"), nil, ""); strings.Contains(string(r.Body), d.ID) {
		t.Error("type filter let a device through")
	}

	postForm(t, "/admin/entities/"+d.ID+"/keys/"+c.Connection.Key.ID+"/revoke", nil).expect(t, http.StatusSeeOther)
	exchange(t, c.APIKey).expect(t, http.StatusUnauthorized)
	postForm(t, "/admin/entities/"+d.ID+"/keys/"+c.Connection.Key.ID+"/revoke", nil).expect(t, http.StatusNotFound)
	postForm(t, "/admin/entities/"+owner.ID+"/keys/"+c.Connection.Key.ID+"/revoke", nil).expect(t, http.StatusNotFound)
}

func TestAdminRateLimits(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	orgPage := "/admin/orgs/" + o.ID

	page := string(call(t, http.MethodGet, orgPage, nil, "").expect(t, http.StatusOK).Body)
	if !strings.Contains(page, "ingest.http.org.signal_count") || !strings.Contains(page, "100,000,000") {
		t.Error("org page does not list the rate limits with their defaults")
	}

	setRateLimit(t, o, "ingest.http.key.signal_count", 5_000_000, 9_000_000)
	postForm(t, orgPage+"/rate-limits/ingest.http.key.concurrent_uploads", url.Values{"burst": {"4"}}).expect(t, http.StatusSeeOther)
	page = string(call(t, http.MethodGet, orgPage, nil, "").expect(t, http.StatusOK).Body)
	if !strings.Contains(page, "5,000,000") || !strings.Contains(page, "9,000,000") || strings.Count(page, ">override<") != 2 {
		t.Error("org page does not show the overrides")
	}
	registry := string(call(t, http.MethodGet, "/admin/rate-limits", nil, "").expect(t, http.StatusOK).Body)
	if !strings.Contains(registry, o.ID) || !strings.Contains(registry, "ingest.http.key.request_count") {
		t.Error("registry page does not list the catalog and the override")
	}

	var perMinute sql.NullInt64
	var burst int64
	if err := db.QueryRow(`SELECT per_minute, burst FROM core.org_rate_limits WHERE org_id = $1 AND limit_key = 'ingest.http.key.concurrent_uploads'`, o.ID).Scan(&perMinute, &burst); err != nil {
		t.Fatal(err)
	}
	if perMinute.Valid || burst != 4 {
		t.Errorf("concurrency override = %v/%d", perMinute, burst)
	}

	postForm(t, orgPage+"/rate-limits/ingest.http.key.signal_count", url.Values{"per_minute": {"0"}, "burst": {"10"}}).expect(t, http.StatusBadRequest)
	postForm(t, orgPage+"/rate-limits/ingest.http.key.signal_count", url.Values{"per_minute": {"lots"}, "burst": {"10"}}).expect(t, http.StatusBadRequest)
	postForm(t, orgPage+"/rate-limits/ingest.nope", url.Values{"burst": {"10"}}).expect(t, http.StatusNotFound)
	postForm(t, "/admin/orgs/org_missing/rate-limits/ingest.http.key.signal_count", url.Values{"per_minute": {"1"}, "burst": {"1"}}).expect(t, http.StatusNotFound)

	postForm(t, orgPage+"/rate-limits/ingest.http.key.signal_count/reset", nil).expect(t, http.StatusSeeOther)
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM core.org_rate_limits WHERE org_id = $1`, o.ID).Scan(&n); err != nil || n != 1 {
		t.Errorf("overrides after reset = %d, %v", n, err)
	}
}

func TestAdminRateLimitUsage(t *testing.T) {
	o, _, d, c, _ := connectedDevice(t)
	setRateLimit(t, o, "ingest.http.org.signal_count", 1, 1000)
	setRateLimit(t, o, "ingest.http.key.signal_count", 1, 2000)
	orgPage := "/admin/orgs/" + o.ID

	page := string(call(t, http.MethodGet, orgPage, nil, "").expect(t, http.StatusOK).Body)
	if !strings.Contains(page, "0 of 1,000") || strings.Contains(page, "Keys in use") {
		t.Error("org page shows usage before any upload")
	}

	uploadOK(t, c.APIKey, readings(400, "x"))
	page = string(call(t, http.MethodGet, orgPage, nil, "").expect(t, http.StatusOK).Body)
	for _, want := range []string{"400 of 1,000", "400 of 2,000", "Keys in use", d.Name, "busiest: " + d.Name} {
		if !strings.Contains(page, want) {
			t.Errorf("org page is missing %q", want)
		}
	}
}

func TestAdminAddRateLimitOverride(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)

	r := postForm(t, "/admin/rate-limits/overrides", url.Values{
		"org": {o.Slug}, "limit": {"ingest.http.key.request_count"}, "per_minute": {"12"}, "burst": {"3"},
	}).expect(t, http.StatusSeeOther)
	if loc := r.Header.Get("Location"); loc != "/admin/orgs/"+o.ID+"#rate-limits" {
		t.Errorf("redirect = %q", loc)
	}
	var perMinute, burst int64
	if err := db.QueryRow(`SELECT per_minute, burst FROM core.org_rate_limits WHERE org_id = $1 AND limit_key = 'ingest.http.key.request_count'`, o.ID).Scan(&perMinute, &burst); err != nil {
		t.Fatal(err)
	}
	if perMinute != 12 || burst != 3 {
		t.Errorf("override = %d/%d", perMinute, burst)
	}

	postForm(t, "/admin/rate-limits/overrides", url.Values{"org": {o.ID}, "limit": {"ingest.http.key.concurrent_uploads"}, "burst": {"5"}}).expect(t, http.StatusSeeOther)
	postForm(t, "/admin/rate-limits/overrides", url.Values{"org": {"no-such-org"}, "limit": {"ingest.http.key.request_count"}, "per_minute": {"1"}, "burst": {"1"}}).expect(t, http.StatusNotFound)
	postForm(t, "/admin/rate-limits/overrides", url.Values{"org": {o.ID}, "limit": {"ingest.nope"}, "burst": {"1"}}).expect(t, http.StatusNotFound)

	registry := string(call(t, http.MethodGet, "/admin/rate-limits", nil, "").expect(t, http.StatusOK).Body)
	if !strings.Contains(registry, o.Slug) {
		t.Error("registry page does not offer the org in the override form")
	}

	r = postForm(t, "/admin/orgs/"+o.ID+"/rate-limits/ingest.http.key.request_count/reset?return=/admin/rate-limits", nil).expect(t, http.StatusSeeOther)
	if loc := r.Header.Get("Location"); loc != "/admin/rate-limits" {
		t.Errorf("reset redirect = %q", loc)
	}
	r = postForm(t, "/admin/orgs/"+o.ID+"/rate-limits/ingest.http.key.concurrent_uploads/reset?return=//evil.example", nil).expect(t, http.StatusSeeOther)
	if loc := r.Header.Get("Location"); loc != "/admin/orgs/"+o.ID+"#rate-limits" {
		t.Errorf("reset redirect to another host = %q", loc)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM core.org_rate_limits WHERE org_id = $1`, o.ID).Scan(&n); err != nil || n != 0 {
		t.Errorf("overrides after reset = %d, %v", n, err)
	}
}

const devAdmin = "admin@mapache-development.racing"

func TestAdminAuditsActions(t *testing.T) {
	e := registerUser(t)
	postForm(t, "/admin/entities/"+e.ID+"/disable", nil).expect(t, http.StatusSeeOther)
	postForm(t, "/admin/entities/"+e.ID+"/enable", nil).expect(t, http.StatusSeeOther)

	for _, action := range []string{"entity.disable", "entity.enable"} {
		var actor string
		err := db.QueryRow(`SELECT actor FROM admin.audit_events WHERE action = $1 AND target = $2`, action, e.ID).Scan(&actor)
		if err != nil {
			t.Fatalf("%s audit event: %v", action, err)
		}
		if actor != devAdmin {
			t.Errorf("%s actor = %q, want %q", action, actor, devAdmin)
		}
	}

	r := call(t, http.MethodGet, "/admin/admins?actor="+url.QueryEscape(devAdmin), nil, "").expect(t, http.StatusOK)
	if !strings.Contains(string(r.Body), e.ID) {
		t.Error("admin activity does not list the disabled entity")
	}
}

func TestAdminManageAdmins(t *testing.T) {
	email := "Admin-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@Example.com"
	lower := strings.ToLower(email)

	postForm(t, "/admin/admins", url.Values{"email": {email}}).expect(t, http.StatusSeeOther)
	postForm(t, "/admin/admins", url.Values{"email": {email}}).expect(t, http.StatusSeeOther)
	r := call(t, http.MethodGet, "/admin/admins", nil, "").expect(t, http.StatusOK)
	if !strings.Contains(string(r.Body), lower) {
		t.Fatalf("admins page does not list %s", lower)
	}
	var addedBy string
	if err := db.QueryRow(`SELECT added_by FROM admin.admins WHERE email = $1`, lower).Scan(&addedBy); err != nil || addedBy != devAdmin {
		t.Errorf("added_by = %q (%v), want %q", addedBy, err, devAdmin)
	}

	postForm(t, "/admin/admins", url.Values{"email": {"not an email"}}).expect(t, http.StatusBadRequest)
	postForm(t, "/admin/admins/remove", url.Values{"email": {devAdmin}}).expect(t, http.StatusBadRequest)

	postForm(t, "/admin/admins/remove", url.Values{"email": {email}}).expect(t, http.StatusSeeOther)
	postForm(t, "/admin/admins/remove", url.Values{"email": {email}}).expect(t, http.StatusNotFound)

	var n int
	if err := db.QueryRow(`SELECT count(*) FROM admin.audit_events WHERE target = $1 AND action IN ('admin.add', 'admin.remove')`, lower).Scan(&n); err != nil || n != 2 {
		t.Errorf("admin.add/remove audit events = %d (%v), want 2", n, err)
	}
}

func TestAdminRejectsCrossOriginWrites(t *testing.T) {
	e := registerUser(t)
	for _, h := range []struct{ name, value string }{
		{"Sec-Fetch-Site", "cross-site"},
		{"Origin", "https://evil.example"},
	} {
		req, err := http.NewRequest(http.MethodPost, baseURL+"/admin/entities/"+e.ID+"/disable", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set(h.name, h.value)
		resp, err := httpClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s: %s = %d, want 403", h.name, h.value, resp.StatusCode)
		}
	}
	loginAs(t, e.Email, testPassword)
}

func TestAdminTelemetryPages(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	result := uploadOK(t, c.APIKey, []sig{
		{Name: "inverter.motor_temp", TS: sessionStart.UnixMicro(), Value: 61.5},
		{Name: "Not A Name", TS: sessionStart.UnixMicro() + 1, Value: 1},
	})
	waitForStream(t, o, owner, "http", func(s streamActivity) bool { return s.Messages == 1 })
	waitForProblems(t, o, owner, url.Values{"vehicle_id": {v.ID}}, 1)

	vid := createVideo(t, c.APIKey)
	uploadInit(t, c.APIKey, vid, []byte("ftyp-init"))
	uploadSegment(t, c.APIKey, vid, 0, []byte("segment-zero"))
	uploadSegment(t, c.APIKey, vid, 2, []byte("segment-two"))
	requestSegment(t, c.APIKey, vid, 3, 10).expect(t, http.StatusOK)

	pages := []struct {
		path string
		want []string
	}{
		{"/admin/", []string{"Vehicles", "Videos", "Signals stored (24h)"}},
		{"/admin/vehicles?org=" + o.ID, []string{v.ID, "GR26", o.Name}},
		{"/admin/vehicles/" + v.ID, []string{"gr26", d.ID, c.Connection.Key.ID, vid.ID, "http", "1 reading of 1 signal"}},
		{"/admin/devices?org=" + o.ID, []string{d.ID, "Logger", "custom", "GR26"}},
		{"/admin/entities/" + d.ID, []string{v.ID, vid.ID, "http"}},
		{"/admin/videos?vehicle=" + v.ID, []string{vid.ID, "recording", "1 pending", "2 / 3"}},
		{"/admin/videos?status=finished&vehicle=" + v.ID, []string{"No videos."}},
		{"/admin/videos/" + vid.ID, []string{"hevc 1280×720", "still recording", "2 of 3 uploaded", "pending"}},
		{"/admin/ingest?org=" + o.ID, []string{"GR26", "Logger", "invalid_signals", result.UploadID}},
		{"/admin/ingest?org=" + o.ID + "&kind=rate_limited", []string{"No problems of this kind."}},
		{"/admin/orgs/" + o.ID, []string{"/admin/vehicles/" + v.ID}},
	}
	for _, p := range pages {
		t.Run(p.path, func(t *testing.T) {
			body := string(call(t, http.MethodGet, p.path, nil, "").expect(t, http.StatusOK).Body)
			for _, want := range p.want {
				if !strings.Contains(body, want) {
					t.Errorf("page does not mention %q", want)
				}
			}
		})
	}
	call(t, http.MethodGet, "/admin/vehicles/veh_missing", nil, "").expect(t, http.StatusNotFound)
	call(t, http.MethodGet, "/admin/videos/vid_missing", nil, "").expect(t, http.StatusNotFound)
}
