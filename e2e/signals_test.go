package e2e

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type signalInfo struct {
	Name        string    `json:"name"`
	Readings    int       `json:"readings"`
	FirstAt     time.Time `json:"first_at"`
	LastAt      time.Time `json:"last_at"`
	LastValue   float64   `json:"last_value"`
	CANSchemaID string    `json:"can_schema_id"`
}

type universalSignal struct {
	Name    string  `json:"name"`
	Default string  `json:"default"`
	Source  string  `json:"source"`
	Scale   float64 `json:"scale"`
	Offset  float64 `json:"offset"`
	Custom  bool    `json:"custom"`
}

type seriesResponse struct {
	BucketMS int64 `json:"bucket_ms"`
	Series   []struct {
		Name   string       `json:"name"`
		Points [][2]float64 `json:"points"`
	} `json:"series"`
}

func signalsVehiclePath(o org, v vehicle) string {
	return "/api/signals/orgs/" + o.ID + "/vehicles/" + v.ID
}

func universalOf(t *testing.T, o org, v vehicle, u user) map[string]universalSignal {
	t.Helper()
	var list []universalSignal
	call(t, http.MethodGet, signalsVehiclePath(o, v)+"/universal", nil, u.Token).expect(t, http.StatusOK).decode(t, &list)
	out := map[string]universalSignal{}
	for _, s := range list {
		out[s.Name] = s
	}
	return out
}

func readSeries(t *testing.T, o org, v vehicle, u user, names string, from, to time.Time, bucket string) seriesResponse {
	t.Helper()
	q := url.Values{"names": {names}, "from": {from.Format(time.RFC3339Nano)}, "to": {to.Format(time.RFC3339Nano)}, "bucket": {bucket}}
	var s seriesResponse
	call(t, http.MethodGet, queryPath(o, v)+"/series?"+q.Encode(), nil, u.Token).expect(t, http.StatusOK).decode(t, &s)
	return s
}

func TestUploadRejectsReservedUniversalNames(t *testing.T) {
	_, _, _, c, _ := connectedDevice(t)
	result := uploadOK(t, c.APIKey, readings(1, "mapache.location.latitude"))
	if result.Accepted != 0 || result.Rejected != 1 || !strings.Contains(result.Errors[0].Error, "reserved") {
		t.Errorf("upload of a universal name = %+v", result)
	}
}

func TestSignalDiscovery(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	uploadOK(t, c.APIKey, readings(3, "vdm.speed"))
	uploadOK(t, c.APIKey, readings(2, "bcu.pack_voltage"))

	var list []signalInfo
	call(t, http.MethodGet, queryPath(o, v)+"/signals", nil, owner.Token).expect(t, http.StatusOK).decode(t, &list)
	if len(list) != 2 || list[0].Name != "bcu.pack_voltage" || list[0].Readings != 2 ||
		list[1].Name != "vdm.speed" || list[1].Readings != 3 || !list[1].LastAt.Equal(sessionStart.Add(2*time.Millisecond)) {
		t.Errorf("signals = %+v", list)
	}
	if len(list) == 2 && (list[1].LastValue != 0.2 || list[1].CANSchemaID != "") {
		t.Errorf("vdm.speed latest = %+v", list[1])
	}

	outsider := newUser(t)
	call(t, http.MethodGet, queryPath(o, v)+"/signals", nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodGet, queryPath(o, v)+"/signals", nil, "").expect(t, http.StatusUnauthorized)
}

func TestUniversalSignalMappings(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	member := join(t, o, owner)

	defaults := universalOf(t, o, v, member)
	lat := defaults["mapache.location.latitude"]
	if lat.Source != "phone.gps.latitude" || lat.Default != "phone.gps.latitude" || lat.Custom || lat.Scale != 1 {
		t.Fatalf("default latitude = %+v", lat)
	}

	body := map[string]any{"source": "tcm.gps.lat_e7", "scale": 1e-7}
	path := signalsVehiclePath(o, v) + "/universal/mapache.location.latitude"
	call(t, http.MethodPut, path, body, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPut, path, map[string]any{"source": "mapache.location.longitude"}, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPut, path, map[string]any{"source": "tcm.gps.lat_e7", "scale": 0}, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPut, signalsVehiclePath(o, v)+"/universal/mapache.location.warp", body, owner.Token).expect(t, http.StatusNotFound)

	var saved universalSignal
	call(t, http.MethodPut, path, body, owner.Token).expect(t, http.StatusOK).decode(t, &saved)
	if !saved.Custom || saved.Source != "tcm.gps.lat_e7" || saved.Scale != 1e-7 {
		t.Errorf("saved mapping = %+v", saved)
	}

	start := sessionStart
	uploadOK(t, c.APIKey, []sig{
		{Name: "tcm.gps.lat_e7", TS: start.UnixMicro(), Value: 344_140_000},
		{Name: "tcm.gps.lat_e7", TS: start.Add(time.Second).UnixMicro(), Value: 344_150_000},
		{Name: "phone.gps.latitude", TS: start.UnixMicro(), Value: 1},
	})
	s := readSeries(t, o, v, member, "mapache.location.latitude,tcm.gps.lat_e7", start, start.Add(2*time.Second), "1s")
	if s.BucketMS != 1000 || len(s.Series) != 2 || len(s.Series[0].Points) != 2 ||
		!near(s.Series[0].Points[0][1], 34.414) || !near(s.Series[0].Points[1][1], 34.415) ||
		s.Series[0].Points[1][0] != float64(start.Add(time.Second).UnixMilli()) ||
		s.Series[1].Points[0][1] != 344_140_000 {
		t.Errorf("series = %+v", s)
	}

	var m metricsResult
	runMetrics(t, o, v, member, start, start.Add(2*time.Second), "1s",
		metricQuery{Name: "lat", Expr: "max:mapache.location.latitude"},
		metricQuery{Name: "raw", Expr: "max:tcm.gps.lat_e7"}).
		expect(t, http.StatusOK).decode(t, &m)
	if lat := m.values(t, "lat"); len(lat) != 2 || lat[0] == nil || !near(*lat[0], 34.414) || lat[1] == nil || !near(*lat[1], 34.415) {
		t.Errorf("metrics latitude = %+v", lat)
	}
	if raw := m.values(t, "raw"); len(raw) != 2 || raw[0] == nil || *raw[0] != 344_140_000 {
		t.Errorf("metrics raw latitude = %+v", raw)
	}
	var table sqlResult
	runSQL(t, o, v, member, "SELECT ts, mapache.location.latitude AS lat FROM signals ORDER BY ts").
		expect(t, http.StatusOK).decode(t, &table)
	if len(table.Rows) != 2 || !near(table.Rows[0][1].(float64), 34.414) {
		t.Errorf("sql latitude = %+v", table.Rows)
	}

	var reset universalSignal
	call(t, http.MethodDelete, path, nil, owner.Token).expect(t, http.StatusOK).decode(t, &reset)
	if reset.Custom || reset.Source != "phone.gps.latitude" {
		t.Errorf("reset mapping = %+v", reset)
	}
	waitFor(t, "the reset mapping to reach query", 5*time.Second, func() (bool, error) {
		s = readSeries(t, o, v, member, "mapache.location.latitude", start, start.Add(2*time.Second), "1s")
		return len(s.Series[0].Points) == 1 && s.Series[0].Points[0][1] == 1, nil
	})

	other := createVehicle(t, o, owner, "GR25", "gr25")
	if universalOf(t, o, other, owner)["mapache.location.latitude"].Custom {
		t.Error("a mapping leaked to another vehicle")
	}

	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	call(t, http.MethodPut, path, body, owner.Token).expect(t, http.StatusConflict)

	call(t, http.MethodGet, "/api/signals/orgs/"+o.ID+"/vehicles/veh_missing/universal", nil, owner.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodGet, "/api/signals/internal/orgs/"+o.ID+"/vehicles/"+v.ID+"/universal", nil, "").expect(t, http.StatusNotFound)
	call(t, http.MethodGet, "/api/query/internal/orgs/"+o.ID+"/vehicles/"+v.ID+"/extent", nil, "").expect(t, http.StatusNotFound)
}

func TestSeriesBoundsItsWindow(t *testing.T) {
	o, v, _, _, owner := connectedDevice(t)
	base := queryPath(o, v) + "/series?names=vdm.speed&"
	from := sessionStart.Format(time.RFC3339)
	call(t, http.MethodGet, base+"from="+from+"&to="+sessionStart.Add(24*time.Hour).Format(time.RFC3339)+"&bucket=1s", nil, owner.Token).
		expect(t, http.StatusBadRequest)
	call(t, http.MethodGet, base+"from="+from+"&to="+from, nil, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodGet, base+"from=yesterday&to="+from, nil, owner.Token).expect(t, http.StatusBadRequest)
}

func near(a, b float64) bool {
	d := a - b
	return d < 1e-9 && d > -1e-9
}
