package e2e

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

const signalsPath = "/api/ingest/signals"

var clickHouseURL = envOr("E2E_CLICKHOUSE_URL", "http://mapache:mapache@localhost:18123/?database=mapache")

// cacheTTL matches INGEST_CACHE_TTL in docker-compose.e2e.yaml.
const cacheTTL = time.Second

type sig struct {
	Name  string  `json:"name"`
	TS    int64   `json:"ts"`
	Value float64 `json:"value"`
}

type uploadResult struct {
	UploadID string `json:"upload_id"`
	Accepted int    `json:"accepted"`
	Rejected int    `json:"rejected"`
	Errors   []struct {
		Index int    `json:"index"`
		Error string `json:"error"`
	} `json:"errors"`
}

var sessionStart = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

func readings(n int, name string) []sig {
	out := make([]sig, n)
	for i := range out {
		out[i] = sig{Name: name, TS: sessionStart.Add(time.Duration(i) * time.Millisecond).UnixMicro(), Value: float64(i) / 10}
	}
	return out
}

func upload(t *testing.T, bearer string, signals any) response {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"signals": signals})
	if err != nil {
		t.Fatal(err)
	}
	return do(t, http.MethodPost, signalsPath, "application/json", bytes.NewReader(raw), bearer)
}

func uploadOK(t *testing.T, bearer string, signals any) uploadResult {
	t.Helper()
	var result uploadResult
	upload(t, bearer, signals).expect(t, http.StatusOK).decode(t, &result)
	if !strings.HasPrefix(result.UploadID, "upl_") {
		t.Errorf("upload_id = %q", result.UploadID)
	}
	return result
}

// queryClickHouse runs a query over ClickHouse's HTTP interface, returning one
// map per row.
func queryClickHouse(t *testing.T, query string) []map[string]any {
	t.Helper()
	resp, err := http.Post(clickHouseURL, "text/plain", strings.NewReader(query+" FORMAT JSONEachRow"))
	if err != nil {
		t.Fatalf("query clickhouse: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("clickhouse answered %d: %s", resp.StatusCode, body)
	}
	var rows []map[string]any
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		var row map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	return rows
}

func countUpload(t *testing.T, uploadID string) int {
	t.Helper()
	rows := queryClickHouse(t, fmt.Sprintf("SELECT toString(count()) AS n FROM signal WHERE upload_id = '%s'", uploadID))
	n, _ := strconv.Atoi(rows[0]["n"].(string))
	return n
}

func connectedDevice(t *testing.T) (org, vehicle, device, connectedKey, user) {
	t.Helper()
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")
	d := createDevice(t, o, owner, "Logger")
	return o, v, d, connect(t, o, v, d, owner), owner
}

func TestUploadAttributesReadingsToTheKey(t *testing.T) {
	o, v, d, c, _ := connectedDevice(t)

	result := uploadOK(t, c.APIKey, []sig{
		{Name: "inverter.motor_temp", TS: sessionStart.UnixMicro(), Value: 61.5},
		{Name: "bcu.pack_voltage", TS: sessionStart.UnixMicro() + 1, Value: 398.25},
	})
	if result.Accepted != 2 || result.Rejected != 0 || len(result.Errors) != 0 {
		t.Fatalf("result = %+v", result)
	}

	rows := queryClickHouse(t, fmt.Sprintf(`
		SELECT org_id, vehicle_id, name, toString(toUnixTimestamp64Micro(ts)) AS ts, value, device_id, uploader_id, can_schema_id
		FROM signal WHERE upload_id = '%s' ORDER BY ts`, result.UploadID))
	if len(rows) != 2 {
		t.Fatalf("stored %d rows, want 2", len(rows))
	}
	first := rows[0]
	want := map[string]any{
		"org_id": o.ID, "vehicle_id": v.ID, "name": "inverter.motor_temp", "ts": strconv.FormatInt(sessionStart.UnixMicro(), 10),
		"value": 61.5, "device_id": d.ID, "uploader_id": d.ID, "can_schema_id": "",
	}
	for k, w := range want {
		if first[k] != w {
			t.Errorf("%s = %v, want %v", k, first[k], w)
		}
	}
}

func TestUploadWithAccessToken(t *testing.T) {
	_, v, _, c, owner := connectedDevice(t)

	result := uploadOK(t, deviceToken(t, c.APIKey), readings(3, "bcu.pack_voltage"))
	rows := queryClickHouse(t, fmt.Sprintf("SELECT DISTINCT vehicle_id FROM signal WHERE upload_id = '%s'", result.UploadID))
	if result.Accepted != 3 || len(rows) != 1 || rows[0]["vehicle_id"] != v.ID {
		t.Errorf("token upload = %+v, vehicles %v", result, rows)
	}

	if msg := upload(t, owner.Token, readings(1, "x")).expect(t, http.StatusForbidden).message(t); msg != "only devices can upload signals" {
		t.Errorf("user upload message = %q", msg)
	}
}

func TestUploadOnlyReachesTheKeysVehicle(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	gr26 := createVehicle(t, o, owner, "GR26", "gr26")
	gr25 := createVehicle(t, o, owner, "GR25", "gr25")
	d := createDevice(t, o, owner, "Logger")
	k26 := connect(t, o, gr26, d, owner)
	k25 := connect(t, o, gr25, d, owner)

	for key, want := range map[string]string{k26.APIKey: gr26.ID, k25.APIKey: gr25.ID} {
		result := uploadOK(t, key, readings(2, "inverter.motor_temp"))
		rows := queryClickHouse(t, fmt.Sprintf("SELECT DISTINCT vehicle_id FROM signal WHERE upload_id = '%s'", result.UploadID))
		if len(rows) != 1 || rows[0]["vehicle_id"] != want {
			t.Errorf("upload landed on %v, want %s", rows, want)
		}
	}
}

func TestUploadRejectsBadReadingsOneByOne(t *testing.T) {
	_, _, _, c, _ := connectedDevice(t)
	now := time.Now()

	result := uploadOK(t, c.APIKey, []any{
		sig{Name: "inverter.motor_temp", TS: sessionStart.UnixMicro(), Value: 1},
		sig{Name: "Inverter Temp", TS: sessionStart.UnixMicro(), Value: 1},
		sig{Name: "old", TS: time.Date(1999, 12, 31, 0, 0, 0, 0, time.UTC).UnixMicro(), Value: 1},
		sig{Name: "future", TS: now.Add(48 * time.Hour).UnixMicro(), Value: 1},
		map[string]any{"name": "missing.value", "ts": sessionStart.UnixMicro()},
		map[string]any{"name": "float.ts", "ts": 1.5, "value": 1},
		map[string]any{"name": "extra", "ts": sessionStart.UnixMicro(), "value": 1, "device_id": "tcm-26"},
		map[string]any{"name": "string.value", "ts": sessionStart.UnixMicro(), "value": "hot"},
		"not an object",
		sig{Name: "bcu.pack_voltage", TS: sessionStart.UnixMicro(), Value: 2},
	})
	if result.Accepted != 2 || result.Rejected != 8 {
		t.Fatalf("result = %+v", result)
	}
	got := map[int]string{}
	for _, e := range result.Errors {
		got[e.Index] = e.Error
	}
	for index, want := range map[int]string{
		1: "lowercase", 2: "before 2000", 3: "ahead", 4: "value is required",
		5: "ts must be an integer", 6: "unknown field", 7: "finite", 8: "object",
	} {
		if !strings.Contains(got[index], want) {
			t.Errorf("error for signals[%d] = %q, want it to mention %q", index, got[index], want)
		}
	}
	if n := countUpload(t, result.UploadID); n != 2 {
		t.Errorf("stored %d rows, want 2", n)
	}
}

func TestUploadRejectsBadRequests(t *testing.T) {
	_, _, _, c, _ := connectedDevice(t)
	post := func(contentType, body string) response {
		return do(t, http.MethodPost, signalsPath, contentType, strings.NewReader(body), c.APIKey)
	}

	do(t, http.MethodPost, signalsPath, "application/json", strings.NewReader(`{"signals":[]}`), "").expect(t, http.StatusUnauthorized)
	upload(t, "mpk_01kd0000000000000000000000.nope", readings(1, "x")).expect(t, http.StatusUnauthorized)
	keyID, _, _ := strings.Cut(c.APIKey, ".")
	upload(t, keyID+".wrong-secret", readings(1, "x")).expect(t, http.StatusUnauthorized)
	upload(t, "not-a-token", readings(1, "x")).expect(t, http.StatusUnauthorized)

	post("text/plain", `{"signals":[]}`).expect(t, http.StatusUnsupportedMediaType)
	post("application/json", `{"signals":[`).expect(t, http.StatusBadRequest)
	post("application/json", `[]`).expect(t, http.StatusBadRequest)
	post("application/json", `{}`).expect(t, http.StatusBadRequest)
	post("application/json", `{"signals":[]}`).expect(t, http.StatusBadRequest)
	if msg := post("application/json", `{"device_id":"tcm-26","signals":[]}`).expect(t, http.StatusBadRequest).message(t); !strings.Contains(msg, "unknown field") {
		t.Errorf("device_id in body message = %q", msg)
	}
}

func uploadEncoded(t *testing.T, bearer, encoding string, body []byte) response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, baseURL+signalsPath, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", encoding)
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{Status: resp.StatusCode, Header: resp.Header, Body: raw}
}

func TestUploadAcceptsCompressedBodies(t *testing.T) {
	_, _, _, c, _ := connectedDevice(t)
	raw, _ := json.Marshal(map[string]any{"signals": readings(500, "inverter.motor_temp")})
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	_, _ = w.Write(raw)
	_ = w.Close()

	var result uploadResult
	uploadEncoded(t, c.APIKey, "gzip", gz.Bytes()).expect(t, http.StatusOK).decode(t, &result)
	if result.Accepted != 500 || countUpload(t, result.UploadID) != 500 {
		t.Errorf("gzip upload = %+v", result)
	}

	uploadEncoded(t, c.APIKey, "gzip", []byte("not gzip")).expect(t, http.StatusBadRequest)
	uploadEncoded(t, c.APIKey, "br", raw).expect(t, http.StatusUnsupportedMediaType)
}

func TestUploadStopsWhenAccessIsTakenAway(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	uploadOK(t, c.APIKey, readings(1, "x"))

	call(t, http.MethodPost, devicesPath(o)+"/"+d.ID+"/disable", nil, owner.Token).expect(t, http.StatusOK)
	time.Sleep(cacheTTL + 200*time.Millisecond)
	upload(t, c.APIKey, readings(1, "x")).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, devicesPath(o)+"/"+d.ID+"/enable", nil, owner.Token).expect(t, http.StatusOK)
	time.Sleep(cacheTTL + 200*time.Millisecond)
	uploadOK(t, c.APIKey, readings(1, "x"))

	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	time.Sleep(cacheTTL + 200*time.Millisecond)
	upload(t, c.APIKey, readings(1, "x")).expect(t, http.StatusConflict)
	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/unarchive", nil, owner.Token).expect(t, http.StatusOK)

	var rotated connectedKey
	call(t, http.MethodPost, connectionPath(o, v, d)+"/key", nil, owner.Token).expect(t, http.StatusOK).decode(t, &rotated)
	time.Sleep(cacheTTL + 200*time.Millisecond)
	upload(t, c.APIKey, readings(1, "x")).expect(t, http.StatusUnauthorized)
	uploadOK(t, rotated.APIKey, readings(1, "x"))

	token := deviceToken(t, rotated.APIKey)
	call(t, http.MethodDelete, connectionPath(o, v, d), nil, owner.Token).expect(t, http.StatusNoContent)
	time.Sleep(cacheTTL + 200*time.Millisecond)
	upload(t, rotated.APIKey, readings(1, "x")).expect(t, http.StatusUnauthorized)
	if msg := upload(t, token, readings(1, "x")).expect(t, http.StatusUnauthorized).message(t); !strings.Contains(msg, "no longer connected") {
		t.Errorf("token after disconnect message = %q", msg)
	}
}

func setRateLimit(t *testing.T, o org, key string, perMinute, burst int) {
	t.Helper()
	form := url.Values{"burst": {strconv.Itoa(burst)}}
	if perMinute > 0 {
		form.Set("per_minute", strconv.Itoa(perMinute))
	}
	postForm(t, "/admin/orgs/"+o.ID+"/rate-limits/"+key, form).expect(t, http.StatusSeeOther)
}

func expectLimited(t *testing.T, r response) {
	t.Helper()
	r.expect(t, http.StatusTooManyRequests)
	if retry, err := strconv.Atoi(r.Header.Get("Retry-After")); err != nil || retry < 1 {
		t.Errorf("Retry-After = %q", r.Header.Get("Retry-After"))
	}
}

func TestUploadSignalCountLimitPerKey(t *testing.T) {
	o, _, _, c, _ := connectedDevice(t)
	setRateLimit(t, o, "ingest.http.key.signal_count", 200_000, 200_000)

	result := uploadOK(t, c.APIKey, readings(150_000, "inverter.motor_temp"))
	if result.Accepted != 150_000 || countUpload(t, result.UploadID) != 150_000 {
		t.Fatalf("large upload = %+v", result)
	}
	expectLimited(t, upload(t, c.APIKey, readings(150_000, "inverter.motor_temp")))

	setRateLimit(t, o, "ingest.http.key.signal_count", 200_000, 100)
	time.Sleep(cacheTTL + 200*time.Millisecond)
	if msg := upload(t, c.APIKey, readings(101, "x")).expect(t, http.StatusRequestEntityTooLarge).message(t); !strings.Contains(msg, "smaller uploads") {
		t.Errorf("over-burst message = %q", msg)
	}
}

func TestUploadRequestCountLimitPerKey(t *testing.T) {
	o, _, _, c, _ := connectedDevice(t)
	setRateLimit(t, o, "ingest.http.key.request_count", 1, 2)

	uploadOK(t, c.APIKey, readings(1, "x"))
	uploadOK(t, c.APIKey, readings(1, "x"))
	expectLimited(t, upload(t, c.APIKey, readings(1, "x")))

	_, _, _, other, _ := connectedDevice(t)
	uploadOK(t, other.APIKey, readings(1, "x"))
}

func TestUploadSignalCountLimitPerOrg(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")
	a := connect(t, o, v, createDevice(t, o, owner, "Logger A"), owner)
	b := connect(t, o, v, createDevice(t, o, owner, "Logger B"), owner)
	setRateLimit(t, o, "ingest.http.org.signal_count", 1000, 1000)

	uploadOK(t, a.APIKey, readings(800, "x"))
	expectLimited(t, upload(t, b.APIKey, readings(800, "x")))

	postForm(t, "/admin/orgs/"+o.ID+"/rate-limits/ingest.http.org.signal_count/reset", nil).expect(t, http.StatusSeeOther)
	time.Sleep(cacheTTL + 200*time.Millisecond)
	uploadOK(t, b.APIKey, readings(800, "x"))
}

func TestIngestInternalRoutesAreNotExposed(t *testing.T) {
	_, _, _, c, _ := connectedDevice(t)
	keyID, _, _ := strings.Cut(c.APIKey, ".")
	call(t, http.MethodPost, "/api/auth/internal/keys/introspect", map[string]string{"api_key": c.APIKey}, "").expect(t, http.StatusNotFound)
	call(t, http.MethodGet, "/api/core/internal/keys/"+keyID+"/connection", nil, "").expect(t, http.StatusNotFound)
}
