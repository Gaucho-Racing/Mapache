package e2e

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func queryPath(o org, v vehicle) string {
	return "/api/query/orgs/" + o.ID + "/vehicles/" + v.ID
}

type metricQuery struct {
	Name   string `json:"name"`
	Expr   string `json:"expr"`
	Hidden bool   `json:"hidden,omitempty"`
}

type metricsResult struct {
	StartMS float64 `json:"start_ms"`
	StepMS  float64 `json:"step_ms"`
	Series  []struct {
		Name   string     `json:"name"`
		Values []*float64 `json:"values"`
	} `json:"series"`
	Stats struct {
		RowsRead   uint64   `json:"rows_read"`
		Statements []string `json:"statements"`
	} `json:"stats"`
	Warnings []string `json:"warnings"`
}

func (r metricsResult) values(t *testing.T, name string) []*float64 {
	t.Helper()
	for _, s := range r.Series {
		if s.Name == name {
			return s.Values
		}
	}
	t.Fatalf("no series %s in %+v", name, r.Series)
	return nil
}

func expectValues(t *testing.T, name string, got []*float64, want ...any) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s has %d buckets, want %d", name, len(got), len(want))
	}
	for i, w := range want {
		switch w := w.(type) {
		case nil:
			if got[i] != nil {
				t.Errorf("%s[%d] = %v, want empty", name, i, *got[i])
			}
		case float64:
			if got[i] == nil || *got[i]-w > 1e-9 || w-*got[i] > 1e-9 {
				t.Errorf("%s[%d] = %v, want %v", name, i, deref(got[i]), w)
			}
		}
	}
}

func deref(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func runMetrics(t *testing.T, o org, v vehicle, u user, from, to time.Time, interval string, queries ...metricQuery) response {
	t.Helper()
	body := map[string]any{"queries": queries, "from": from, "to": to, "interval": interval}
	return call(t, http.MethodPost, queryPath(o, v)+"/metrics", body, u.Token)
}

// packReadings are two seconds of pack current and voltage from sessionStart.
func packReadings() []sig {
	at := func(d time.Duration) int64 { return sessionStart.Add(d).UnixMicro() }
	return []sig{
		{Name: "bcu.pack_current", TS: at(0), Value: 10},
		{Name: "bcu.pack_current", TS: at(500 * time.Millisecond), Value: 20},
		{Name: "bcu.pack_current", TS: at(time.Second), Value: 30},
		{Name: "bcu.pack_voltage", TS: at(0), Value: 400},
		{Name: "bcu.pack_voltage", TS: at(time.Second), Value: 410},
	}
}

func TestQueryMetricsAggregatesAndCombinesSignals(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	uploadOK(t, c.APIKey, packReadings())

	var got metricsResult
	runMetrics(t, o, v, owner, sessionStart, sessionStart.Add(3*time.Second), "1s",
		metricQuery{Name: "cur", Expr: "bcu.pack_current"},
		metricQuery{Name: "peak", Expr: "max:bcu.pack_current"},
		metricQuery{Name: "n", Expr: "bcu.pack_current.rollup(count)"},
		metricQuery{Name: "volts", Expr: "bcu.pack_voltage", Hidden: true},
		metricQuery{Name: "power", Expr: "$cur * $volts / 1000"},
		metricQuery{Name: "filled", Expr: "fill(bcu.pack_current, last)"},
		metricQuery{Name: "high", Expr: "bcu.pack_current > 20"},
	).expect(t, http.StatusOK).decode(t, &got)

	if got.StartMS != float64(sessionStart.UnixMilli()) || got.StepMS != 1000 {
		t.Fatalf("grid starts at %v every %vms, want %v every 1000ms", got.StartMS, got.StepMS, sessionStart.UnixMilli())
	}
	expectValues(t, "cur", got.values(t, "cur"), 15.0, 30.0, nil)
	expectValues(t, "peak", got.values(t, "peak"), 20.0, 30.0, nil)
	expectValues(t, "n", got.values(t, "n"), 2.0, 1.0, nil)
	expectValues(t, "power", got.values(t, "power"), 6.0, 12.3, nil)
	expectValues(t, "filled", got.values(t, "filled"), 15.0, 30.0, 30.0)
	expectValues(t, "high", got.values(t, "high"), 0.0, 1.0, nil)
	for _, s := range got.Series {
		if s.Name == "volts" {
			t.Error("hidden query volts was returned")
		}
	}
	if got.Stats.RowsRead == 0 || len(got.Stats.Statements) != 1 {
		t.Errorf("stats = %+v, want rows read by one statement", got.Stats)
	}
}

func TestQueryMetricsFilterByDevice(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	other := createDevice(t, o, owner, "Second logger")
	c2 := connect(t, o, v, other, owner)
	uploadOK(t, c.APIKey, []sig{{Name: "vdm.speed", TS: sessionStart.UnixMicro(), Value: 10}})
	uploadOK(t, c2.APIKey, []sig{{Name: "vdm.speed", TS: sessionStart.Add(time.Millisecond).UnixMicro(), Value: 30}})

	var got metricsResult
	runMetrics(t, o, v, owner, sessionStart, sessionStart.Add(time.Second), "1s",
		metricQuery{Name: "all", Expr: "vdm.speed"},
		metricQuery{Name: "first", Expr: "vdm.speed{device:" + d.ID + "}"},
		metricQuery{Name: "others", Expr: "vdm.speed{!device:" + d.ID + "}"},
	).expect(t, http.StatusOK).decode(t, &got)
	expectValues(t, "all", got.values(t, "all"), 20.0)
	expectValues(t, "first", got.values(t, "first"), 10.0)
	expectValues(t, "others", got.values(t, "others"), 30.0)
}

func TestQueryMetricsReportWhereAnExpressionIsWrong(t *testing.T) {
	o, v, _, _, owner := connectedDevice(t)
	cases := []struct {
		expr, message string
	}{
		{"bcu.pack_current +", "expected a value"},
		{"nope(bcu.pack_current)", "unknown function nope"},
		{"Bcu.pack_current", "signal names are lowercase"},
		{"bcu.pack_current{colour:red}", "filter on one of"},
		{"$missing", "there is no query named $missing"},
	}
	for _, tc := range cases {
		var body struct {
			Query   string `json:"query"`
			Pos     *int   `json:"pos"`
			Message string `json:"message"`
		}
		runMetrics(t, o, v, owner, sessionStart, sessionStart.Add(time.Second), "",
			metricQuery{Name: "a", Expr: tc.expr}).expect(t, http.StatusBadRequest).decode(t, &body)
		if body.Query != "a" || !strings.Contains(body.Message, tc.message) {
			t.Errorf("%q: got %+v, want query a and %q", tc.expr, body, tc.message)
		}
	}
	runMetrics(t, o, v, owner, sessionStart, sessionStart.Add(time.Hour), "1ms",
		metricQuery{Name: "a", Expr: "vdm.speed"}).expect(t, http.StatusBadRequest)
}

type sqlResult struct {
	Columns []struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	} `json:"columns"`
	Rows [][]any `json:"rows"`
}

func runSQL(t *testing.T, o org, v vehicle, u user, sql string) response {
	t.Helper()
	body := map[string]any{"sql": sql, "resolution": "1s", "from": sessionStart, "to": sessionStart.Add(time.Hour)}
	return call(t, http.MethodPost, queryPath(o, v)+"/sql", body, u.Token)
}

func TestQuerySQLReadsTheVehiclesSignals(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	uploadOK(t, c.APIKey, packReadings())
	// Another organization's readings under the same names must never show.
	_, _, _, other, _ := connectedDevice(t)
	uploadOK(t, other.APIKey, packReadings())

	var wide sqlResult
	runSQL(t, o, v, owner, "SELECT ts, bcu.pack_current AS cur, bcu.pack_voltage FROM signals ORDER BY ts").
		expect(t, http.StatusOK).decode(t, &wide)
	if len(wide.Columns) != 3 || wide.Columns[0].Kind != "time" || wide.Columns[1].Name != "cur" || wide.Columns[2].Name != "bcu.pack_voltage" {
		t.Fatalf("columns = %+v", wide.Columns)
	}
	if len(wide.Rows) != 2 || wide.Rows[0][1] != 15.0 || wide.Rows[1][2] != 410.0 {
		t.Fatalf("rows = %v, want two seconds averaged", wide.Rows)
	}

	var long sqlResult
	runSQL(t, o, v, owner, "SELECT name, count() AS n FROM readings GROUP BY name ORDER BY name").
		expect(t, http.StatusOK).decode(t, &long)
	if len(long.Rows) != 2 || long.Rows[0][0] != "bcu.pack_current" || long.Rows[0][1] != 3.0 || long.Rows[1][1] != 2.0 {
		t.Fatalf("rows = %v, want 3 currents and 2 voltages", long.Rows)
	}
}

func TestQuerySQLStaysInsideTheVehicle(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	uploadOK(t, c.APIKey, packReadings())
	for _, sql := range []string{
		"SELECT * FROM signal",
		"SELECT * FROM system.tables",
		"SELECT * FROM url('http://example.com', CSV, 'a String')",
		"SELECT file('/etc/passwd') FROM readings",
		"SELECT 1 FROM readings WHERE name IN signal",
		"SELECT 1 FROM readings SETTINGS max_rows_to_read = 0",
		"SELECT 1 FROM readings FORMAT JSON",
		"INSERT INTO signal (name) VALUES ('x')",
		"SELECT 1 FROM readings; SELECT 2 FROM readings",
		"SELECT count() FROM readings WHERE org_id != ''",
	} {
		r := runSQL(t, o, v, owner, sql)
		if r.Status != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400: %s", sql, r.Status, r.Body)
		}
	}
}

func TestQueryIsForMembersOfTheVehiclesOrganization(t *testing.T) {
	o, v, _, _, _ := connectedDevice(t)
	stranger := newUser(t)
	runMetrics(t, o, v, stranger, sessionStart, sessionStart.Add(time.Second), "", metricQuery{Name: "a", Expr: "vdm.speed"}).
		expect(t, http.StatusNotFound)
	runSQL(t, o, v, stranger, "SELECT 1 FROM readings").expect(t, http.StatusNotFound)
	call(t, http.MethodPost, queryPath(o, v)+"/sql", map[string]string{"sql": "SELECT 1 FROM readings"}, "").
		expect(t, http.StatusUnauthorized)
	otherOrg := createOrg(t, stranger)
	call(t, http.MethodPost, "/api/query/orgs/"+otherOrg.ID+"/vehicles/"+v.ID+"/sql",
		map[string]string{"sql": "SELECT 1 FROM readings"}, stranger.Token).expect(t, http.StatusNotFound)
}

type liveMessage struct {
	Type    string `json:"type"`
	ID      string `json:"id"`
	Message string `json:"message"`
	Series  []struct {
		Name   string     `json:"name"`
		Values []*float64 `json:"values"`
	} `json:"series"`
	Lag *struct {
		DeviceMS float64 `json:"device_ms"`
	} `json:"lag"`
}

func dialLive(t *testing.T, ctx context.Context, o org, v vehicle, token string) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(baseURL, "http") + queryPath(o, v) + "/live"
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial live: %v", err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	if err := wsjson.Write(ctx, conn, map[string]string{"type": "auth", "token": token}); err != nil {
		t.Fatalf("auth: %v", err)
	}
	return conn
}

func nextLive(t *testing.T, ctx context.Context, conn *websocket.Conn) liveMessage {
	t.Helper()
	var m liveMessage
	if err := wsjson.Read(ctx, conn, &m); err != nil {
		t.Fatalf("read live: %v", err)
	}
	return m
}

func TestQueryLiveStreamsReadingsAsTheyArrive(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn := dialLive(t, ctx, o, v, owner.Token)
	if m := nextLive(t, ctx, conn); m.Type != "ready" {
		t.Fatalf("first message = %+v, want ready", m)
	}
	err := wsjson.Write(ctx, conn, map[string]any{
		"type": "subscribe", "id": "speed", "window": "10s", "interval": "100ms",
		"queries": []metricQuery{{Name: "kmh", Expr: "vdm.speed * 3.6"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if m := nextLive(t, ctx, conn); m.Type != "snapshot" || m.ID != "speed" || len(m.Series) != 1 || len(m.Series[0].Values) != 100 {
		t.Fatalf("snapshot = %+v, want 100 buckets of kmh", m)
	}

	mq := connectMQTT(t, c.APIKey)
	sent := time.Now()
	if _, err := mq.publishSignals(t, keyIDOf(c.APIKey), []sig{{Name: "vdm.speed", TS: sent.UnixMicro(), Value: 10}}, ""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	for {
		m := nextLive(t, ctx, conn)
		if m.Type != "update" || len(m.Series) == 0 {
			continue
		}
		found := false
		for _, v := range m.Series[0].Values {
			if v != nil && *v == 36 {
				found = true
			}
		}
		if !found {
			continue
		}
		if elapsed := time.Since(sent); elapsed > 2*time.Second {
			t.Errorf("reading took %s to stream", elapsed)
		}
		if m.Lag == nil || m.Lag.DeviceMS <= 0 {
			t.Errorf("update has no lag: %+v", m.Lag)
		}
		return
	}
}

func TestQueryLiveIsForMembers(t *testing.T) {
	o, v, _, _, _ := connectedDevice(t)
	stranger := newUser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn := dialLive(t, ctx, o, v, stranger.Token)
	var m liveMessage
	err := wsjson.Read(ctx, conn, &m)
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("stranger got %+v, err %v; want the connection closed as a policy violation", m, err)
	}
}

func TestQueryLiveReportsBadQueries(t *testing.T) {
	o, v, _, _, owner := connectedDevice(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn := dialLive(t, ctx, o, v, owner.Token)
	nextLive(t, ctx, conn)
	_ = wsjson.Write(ctx, conn, map[string]any{
		"type": "subscribe", "id": "bad", "window": "10s",
		"queries": []metricQuery{{Name: "a", Expr: "vdm.speed +"}},
	})
	if m := nextLive(t, ctx, conn); m.Type != "error" || m.ID != "bad" || !strings.Contains(m.Message, "expected a value") {
		t.Fatalf("got %+v, want an error for query bad", m)
	}
}
