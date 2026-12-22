package e2e

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"
)

type streamActivity struct {
	VehicleID      string     `json:"vehicle_id"`
	DeviceID       string     `json:"device_id"`
	Transport      string     `json:"transport"`
	LastAt         *time.Time `json:"last_at"`
	Messages       int        `json:"messages"`
	Flagged        int        `json:"flagged"`
	Refused        int        `json:"refused"`
	Accepted       int        `json:"accepted"`
	Rejected       int        `json:"rejected"`
	Bytes          int        `json:"bytes"`
	AcceptedSeries []int      `json:"accepted_series"`
	FlaggedSeries  []int      `json:"flagged_series"`
}

type activity struct {
	From          time.Time        `json:"from"`
	To            time.Time        `json:"to"`
	BucketSeconds int              `json:"bucket_seconds"`
	Streams       []streamActivity `json:"streams"`
}

type ingestProblem struct {
	At        time.Time `json:"at"`
	VehicleID string    `json:"vehicle_id"`
	DeviceID  string    `json:"device_id"`
	KeyID     string    `json:"key_id"`
	Transport string    `json:"transport"`
	Kind      string    `json:"kind"`
	Message   string    `json:"message"`
	UploadID  string    `json:"upload_id"`
	Accepted  int       `json:"accepted"`
	Rejected  int       `json:"rejected"`
	Errors    []struct {
		Index int    `json:"index"`
		Error string `json:"error"`
	} `json:"errors"`
}

// activityWait covers INGEST_ACTIVITY_FLUSH_INTERVAL in docker-compose.e2e.yaml
// plus the broker paths' own batching.
const activityWait = 15 * time.Second

func activityPath(o org) string { return "/api/ingest/orgs/" + o.ID + "/activity" }
func problemsPath(o org) string { return "/api/ingest/orgs/" + o.ID + "/problems" }

func readActivity(t *testing.T, o org, u user, rng string) activity {
	t.Helper()
	var a activity
	call(t, http.MethodGet, activityPath(o)+"?range="+rng, nil, u.Token).expect(t, http.StatusOK).decode(t, &a)
	return a
}

func readProblems(t *testing.T, o org, u user, query url.Values) []ingestProblem {
	t.Helper()
	var p []ingestProblem
	call(t, http.MethodGet, problemsPath(o)+"?"+query.Encode(), nil, u.Token).expect(t, http.StatusOK).decode(t, &p)
	return p
}

// waitForStream polls until the stream matches, since replicas write activity
// on a timer.
func waitForStream(t *testing.T, o org, u user, transport string, done func(streamActivity) bool) streamActivity {
	t.Helper()
	deadline := time.Now().Add(activityWait)
	var last []streamActivity
	for time.Now().Before(deadline) {
		last = readActivity(t, o, u, "1h").Streams
		for _, s := range last {
			if s.Transport == transport && done(s) {
				return s
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("no %s stream matched within %s; streams = %+v", transport, activityWait, last)
	return streamActivity{}
}

func waitForProblems(t *testing.T, o org, u user, query url.Values, want int) []ingestProblem {
	t.Helper()
	deadline := time.Now().Add(activityWait)
	var got []ingestProblem
	for time.Now().Before(deadline) {
		if got = readProblems(t, o, u, query); len(got) >= want {
			return got
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("got %d problems within %s, want %d: %+v", len(got), activityWait, want, got)
	return nil
}

func sum(values []int) int {
	total := 0
	for _, v := range values {
		total += v
	}
	return total
}

func TestIngestActivityCountsUploadsPerStream(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)

	result := uploadOK(t, c.APIKey, []sig{
		{Name: "inverter.motor_temp", TS: sessionStart.UnixMicro(), Value: 61.5},
		{Name: "bcu.pack_voltage", TS: sessionStart.UnixMicro() + 1, Value: 398.25},
		{Name: "Not A Name", TS: sessionStart.UnixMicro() + 2, Value: 1},
	})
	uploadOK(t, c.APIKey, readings(10, "vdm.speed"))

	s := waitForStream(t, o, owner, "http", func(s streamActivity) bool { return s.Messages == 2 })
	if s.VehicleID != v.ID || s.DeviceID != d.ID {
		t.Errorf("stream = %s/%s, want %s/%s", s.VehicleID, s.DeviceID, v.ID, d.ID)
	}
	if s.Accepted != 12 || s.Rejected != 1 || s.Flagged != 1 || s.Refused != 0 || s.Bytes == 0 || s.LastAt == nil {
		t.Errorf("stream = %+v", s)
	}
	if sum(s.AcceptedSeries) != 12 || sum(s.FlaggedSeries) != 1 {
		t.Errorf("series = %v / %v", s.AcceptedSeries, s.FlaggedSeries)
	}

	a := readActivity(t, o, owner, "24h")
	if a.BucketSeconds != 900 || len(a.Streams) != 1 || len(a.Streams[0].AcceptedSeries) != 96 || a.To.Sub(a.From) != 24*time.Hour {
		t.Errorf("24h activity = %d s buckets, %d streams, %s", a.BucketSeconds, len(a.Streams), a.To.Sub(a.From))
	}

	problems := waitForProblems(t, o, owner, url.Values{"range": {"1h"}}, 1)
	p := problems[0]
	if p.Kind != "invalid_signals" || p.Transport != "http" || p.UploadID != result.UploadID || p.KeyID != keyIDOf(c.APIKey) ||
		p.Accepted != 2 || p.Rejected != 1 || len(p.Errors) != 1 || p.Errors[0].Index != 2 {
		t.Errorf("problem = %+v", p)
	}
}

func TestIngestActivityRecordsRefusedUploads(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	setRateLimit(t, o, "ingest.http.key.request_count", 1, 1)

	uploadOK(t, c.APIKey, readings(1, "vdm.speed"))
	expectLimited(t, upload(t, c.APIKey, readings(1, "vdm.speed")))
	expectLimited(t, upload(t, c.APIKey, readings(1, "vdm.speed")))

	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	time.Sleep(2 * cacheTTL)
	upload(t, c.APIKey, readings(1, "vdm.speed")).expect(t, http.StatusConflict)

	s := waitForStream(t, o, owner, "http", func(s streamActivity) bool { return s.Messages == 4 })
	if s.Accepted != 1 || s.Refused != 3 || s.Flagged != 3 {
		t.Errorf("stream = %+v", s)
	}
	kinds := map[string]int{}
	for _, p := range waitForProblems(t, o, owner, url.Values{"range": {"1h"}}, 3) {
		kinds[p.Kind]++
	}
	if kinds["rate_limited"] != 2 || kinds["credential"] != 1 {
		t.Errorf("problem kinds = %v", kinds)
	}
}

func TestIngestActivityCoversBrokers(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	keyID := keyIDOf(c.APIKey)

	client := connectMQTT(t, c.APIKey)
	if _, err := client.publishRaw(t, "ingest/"+keyID+"/signals", []byte("not json"), "bad"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.publishSignals(t, keyID, readings(5, "vdm.speed"), "good"); err != nil {
		t.Fatal(err)
	}
	mqtt := waitForStream(t, o, owner, "mqtt", func(s streamActivity) bool { return s.Messages == 2 })
	if mqtt.Accepted != 5 || mqtt.Refused != 1 || mqtt.Flagged != 1 {
		t.Errorf("mqtt stream = %+v", mqtt)
	}
	problems := waitForProblems(t, o, owner, url.Values{"range": {"1h"}, "transport": {"mqtt"}}, 1)
	if problems[0].Kind != "malformed" || problems[0].VehicleID != v.ID {
		t.Errorf("mqtt problem = %+v", problems[0])
	}

	topics := enableKafka(t, o, v, d, owner)
	produceSignals(t, kafkaClient(t, deviceToken(t, c.APIKey)), topics.SignalsTopic, readings(3, "vdm.speed"))
	kafka := waitForStream(t, o, owner, "kafka", func(s streamActivity) bool { return s.Messages == 1 })
	if kafka.Accepted != 3 || kafka.Flagged != 0 {
		t.Errorf("kafka stream = %+v", kafka)
	}
	if got := readProblems(t, o, owner, url.Values{"range": {"1h"}, "transport": {"kafka"}}); len(got) != 0 {
		t.Errorf("kafka problems = %+v", got)
	}
}

func TestIngestProblemsFilterAndPage(t *testing.T) {
	o, v, d, c, owner := connectedDevice(t)
	other := createVehicle(t, o, owner, "GR25", "gr25")
	otherKey := connect(t, o, other, d, owner)

	for range 3 {
		upload(t, c.APIKey, readings(1, "Bad")).expect(t, http.StatusOK)
	}
	upload(t, otherKey.APIKey, readings(1, "Bad")).expect(t, http.StatusOK)

	all := waitForProblems(t, o, owner, url.Values{"range": {"1h"}}, 4)
	if len(all) != 4 {
		t.Fatalf("problems = %d, want 4", len(all))
	}
	for i := 1; i < len(all); i++ {
		if all[i].At.After(all[i-1].At) {
			t.Errorf("problems are not newest first: %v then %v", all[i-1].At, all[i].At)
		}
	}
	byVehicle := readProblems(t, o, owner, url.Values{"range": {"1h"}, "vehicle_id": {v.ID}})
	if len(byVehicle) != 3 {
		t.Errorf("problems for %s = %d, want 3", v.ID, len(byVehicle))
	}
	page := readProblems(t, o, owner, url.Values{"range": {"1h"}, "limit": {"2"}})
	rest := readProblems(t, o, owner, url.Values{"range": {"1h"}, "before": {page[1].At.Format(time.RFC3339Nano)}})
	if len(page) != 2 || len(rest) != 2 {
		t.Errorf("pages = %d + %d, want 2 + 2", len(page), len(rest))
	}

	call(t, http.MethodGet, problemsPath(o)+"?limit=0", nil, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodGet, problemsPath(o)+"?before=yesterday", nil, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodGet, activityPath(o)+"?range=2h", nil, owner.Token).expect(t, http.StatusBadRequest)
}

func TestIngestActivityFiltersByDevice(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	other := createDevice(t, o, owner, "Pit logger")
	otherKey := connect(t, o, v, other, owner)

	uploadOK(t, c.APIKey, readings(3, "vdm.speed"))
	uploadOK(t, otherKey.APIKey, readings(5, "vdm.speed"))

	deadline := time.Now().Add(activityWait)
	for len(readActivity(t, o, owner, "1h").Streams) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("both devices' streams did not appear within %s", activityWait)
		}
		time.Sleep(250 * time.Millisecond)
	}

	var a activity
	call(t, http.MethodGet, activityPath(o)+"?range=1h&device_id="+other.ID, nil, owner.Token).
		expect(t, http.StatusOK).decode(t, &a)
	if len(a.Streams) != 1 || a.Streams[0].DeviceID != other.ID || a.Streams[0].Accepted != 5 {
		t.Errorf("streams for %s = %+v", other.ID, a.Streams)
	}
}

func TestIngestActivityIsForMembersOnly(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	member := join(t, o, owner)
	outsider := newUser(t)

	for _, path := range []string{activityPath(o), problemsPath(o), summaryPath(o, v)} {
		call(t, http.MethodGet, path, nil, member.Token).expect(t, http.StatusOK)
		call(t, http.MethodGet, path, nil, outsider.Token).expect(t, http.StatusNotFound)
		call(t, http.MethodGet, path, nil, c.APIKey).expect(t, http.StatusForbidden)
		call(t, http.MethodGet, path, nil, deviceToken(t, c.APIKey)).expect(t, http.StatusForbidden)
		call(t, http.MethodGet, path, nil, "").expect(t, http.StatusUnauthorized)
		call(t, http.MethodGet, path, nil, "not-a-token").expect(t, http.StatusUnauthorized)
	}

	var a activity
	call(t, http.MethodGet, activityPath(o), nil, member.Token).expect(t, http.StatusOK).decode(t, &a)
	if raw, _ := json.Marshal(a.Streams); string(raw) != "[]" {
		t.Errorf("streams before any upload = %s, want []", raw)
	}
}

type vehicleSummary struct {
	Signals        int        `json:"signals"`
	UniqueSignals  int        `json:"unique_signals"`
	FirstReadingAt *time.Time `json:"first_reading_at"`
	LastReadingAt  *time.Time `json:"last_reading_at"`
	Uploads        int        `json:"uploads"`
	UploadsWeek    int        `json:"uploads_week"`
	Bytes          int        `json:"bytes"`
	BytesWeek      int        `json:"bytes_week"`
	Devices        int        `json:"devices"`
	LastUploadAt   *time.Time `json:"last_upload_at"`
	LastTransport  string     `json:"last_transport"`
}

func summaryPath(o org, v vehicle) string {
	return "/api/ingest/orgs/" + o.ID + "/vehicles/" + v.ID + "/summary"
}

func TestVehicleSummary(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	idle := createVehicle(t, o, owner, "GR25", "gr25")

	var s vehicleSummary
	call(t, http.MethodGet, summaryPath(o, v), nil, owner.Token).expect(t, http.StatusOK).decode(t, &s)
	if s != (vehicleSummary{}) {
		t.Errorf("summary before any upload = %+v", s)
	}

	uploadOK(t, c.APIKey, readings(3, "vdm.speed"))
	uploadOK(t, c.APIKey, readings(2, "bcu.pack_voltage"))
	waitForStream(t, o, owner, "http", func(s streamActivity) bool { return s.Messages == 2 })

	call(t, http.MethodGet, summaryPath(o, v), nil, owner.Token).expect(t, http.StatusOK).decode(t, &s)
	if s.Signals != 5 || s.UniqueSignals != 2 || s.Uploads != 2 || s.UploadsWeek != 2 || s.Devices != 1 ||
		s.LastTransport != "http" || s.Bytes == 0 || s.BytesWeek != s.Bytes || s.LastUploadAt == nil {
		t.Errorf("summary = %+v", s)
	}
	if s.FirstReadingAt == nil || !s.FirstReadingAt.Equal(sessionStart) ||
		s.LastReadingAt == nil || !s.LastReadingAt.Equal(sessionStart.Add(2*time.Millisecond)) {
		t.Errorf("readings span %v to %v", s.FirstReadingAt, s.LastReadingAt)
	}

	var empty vehicleSummary
	call(t, http.MethodGet, summaryPath(o, idle), nil, owner.Token).expect(t, http.StatusOK).decode(t, &empty)
	if empty != (vehicleSummary{}) {
		t.Errorf("idle vehicle summary = %+v", empty)
	}
}
