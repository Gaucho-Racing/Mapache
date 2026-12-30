package e2e

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

const framesPath = "/api/ingest/frames"

type frameResult struct {
	UploadID  string `json:"upload_id"`
	Accepted  int    `json:"accepted"`
	Rejected  int    `json:"rejected"`
	Signals   int    `json:"signals"`
	Undecoded int    `json:"undecoded"`
	Errors    []struct {
		Index int    `json:"index"`
		Error string `json:"error"`
	} `json:"errors"`
}

type canFrame struct {
	TS       int64
	ID       uint32
	Extended bool
	Data     []byte
}

const batteryID = 0x18FEF1FE

func statusFrame(ts int64) canFrame {
	return canFrame{TS: ts, ID: 256, Data: []byte{0x10, 0x27, 0, 0, 0, 0, 0, 0}}
}

func batteryFrame(ts int64) canFrame {
	data := make([]byte, 64)
	data[1], data[2] = 0x74, 0x0E
	return canFrame{TS: ts, ID: batteryID, Extended: true, Data: data}
}

func jsonFrames(frames ...canFrame) []map[string]any {
	out := make([]map[string]any, len(frames))
	for i, f := range frames {
		out[i] = map[string]any{"ts": f.TS, "id": f.ID, "extended": f.Extended, "data": hex.EncodeToString(f.Data)}
	}
	return out
}

func binaryFrames(base int64, frames ...canFrame) []byte {
	var b bytes.Buffer
	b.WriteString("MCF\x01")
	_ = binary.Write(&b, binary.LittleEndian, base)
	for _, f := range frames {
		id := f.ID
		if f.Extended {
			id |= 1 << 31
		}
		_ = binary.Write(&b, binary.LittleEndian, uint32(f.TS-base))
		_ = binary.Write(&b, binary.LittleEndian, id)
		b.WriteByte(0)
		b.WriteByte(byte(len(f.Data)))
		b.Write(f.Data)
	}
	return b.Bytes()
}

// canVehicle is a connected device on a vehicle whose CAN Database decodes
// statusDBC from the start of the year.
func canVehicle(t *testing.T) (org, vehicle, device, connectedKey, user, canVersionDetail) {
	t.Helper()
	o, v, d, c, owner := connectedDevice(t)
	db := createCANDatabase(t, o, owner, "GR26")
	version := publishDBC(t, o, db, owner, "gr26.dbc", "First", statusDBC)
	since := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	bus := createCANBus(t, o, v, owner, 0, "Primary")
	assignCAN(t, o, v, bus, owner, map[string]any{"version_id": version.ID, "effective_from": since}, http.StatusCreated)
	return o, v, d, c, owner, version
}

func uploadFrames(t *testing.T, bearer, contentType string, body []byte) response {
	t.Helper()
	return do(t, http.MethodPost, framesPath, contentType, bytes.NewReader(body), bearer)
}

func uploadFramesOK(t *testing.T, bearer, contentType string, body []byte) frameResult {
	t.Helper()
	var result frameResult
	uploadFrames(t, bearer, contentType, body).expect(t, http.StatusOK).decode(t, &result)
	return result
}

func framesJSON(t *testing.T, frames any) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"frames": frames})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type decodedSignal struct {
	Name  string
	TS    int64
	Value float64
}

func decodedSignals(t *testing.T, v vehicle, schemaID string) []decodedSignal {
	t.Helper()
	rows := queryClickHouse(t, fmt.Sprintf(`
		SELECT name, toString(toUnixTimestamp64Micro(ts)) AS ts, value, can_schema_id
		FROM signal FINAL WHERE vehicle_id = '%s' ORDER BY ts, name`, v.ID))
	out := make([]decodedSignal, 0, len(rows))
	for _, r := range rows {
		if r["can_schema_id"] != schemaID {
			t.Errorf("can_schema_id = %v, want %s", r["can_schema_id"], schemaID)
		}
		ts, _ := strconv.ParseInt(r["ts"].(string), 10, 64)
		out = append(out, decodedSignal{Name: r["name"].(string), TS: ts, Value: r["value"].(float64)})
	}
	return out
}

func expectDecoded(t *testing.T, got []decodedSignal, want []decodedSignal) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("signals = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Name != want[i].Name || got[i].TS != want[i].TS || got[i].Value-want[i].Value > 1e-9 || want[i].Value-got[i].Value > 1e-9 {
			t.Errorf("signal %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func storedFrames(t *testing.T, v vehicle, want int, wait time.Duration) int {
	t.Helper()
	n := 0
	for deadline := time.Now().Add(wait); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		rows := queryClickHouse(t, fmt.Sprintf("SELECT toString(count()) AS n FROM can_frame FINAL WHERE vehicle_id = '%s'", v.ID))
		n, _ = strconv.Atoi(rows[0]["n"].(string))
		if n >= want {
			return n
		}
	}
	return n
}

func statusAndBattery(ts int64) []decodedSignal {
	return []decodedSignal{
		{Name: "ecu.speed", TS: ts, Value: 100},
		{Name: "ecu.torque", TS: ts, Value: -10},
		{Name: "ecu.cellvoltage", TS: ts + 1000, Value: 3.7},
		{Name: "ecu.mode", TS: ts + 1000, Value: 0},
	}
}

func TestFrameUploadStoresFramesAndDecodedSignals(t *testing.T) {
	o, v, d, c, owner, version := canVehicle(t)
	ts := sessionStart.UnixMicro()

	frames := jsonFrames(statusFrame(ts), batteryFrame(ts+1000), canFrame{TS: ts + 2000, ID: 0x123, Data: []byte{1, 2}})
	frames = append(frames,
		map[string]any{"ts": ts + 3000, "id": 0x800, "extended": false, "data": "00"},
		map[string]any{"ts": ts + 4000, "id": 0x100, "data": "000000000000000000"},
	)
	result := uploadFramesOK(t, c.APIKey, "application/json", framesJSON(t, frames))
	if result.Accepted != 3 || result.Rejected != 2 || result.Signals != 4 || result.Undecoded != 1 {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Errors) != 2 || result.Errors[0].Index != 3 || result.Errors[1].Index != 4 {
		t.Errorf("errors = %+v", result.Errors)
	}

	rows := queryClickHouse(t, fmt.Sprintf(`
		SELECT org_id, device_id, uploader_id, upload_id, toString(can_id) AS can_id, extended, hex(data) AS data
		FROM can_frame WHERE vehicle_id = '%s' ORDER BY ts`, v.ID))
	if len(rows) != 3 {
		t.Fatalf("frames = %v", rows)
	}
	for _, r := range rows {
		if r["org_id"] != o.ID || r["device_id"] != d.ID || r["uploader_id"] != d.ID || r["upload_id"] != result.UploadID {
			t.Errorf("attribution = %v", r)
		}
	}
	if rows[1]["can_id"] != strconv.Itoa(batteryID) || rows[1]["extended"] != true || len(rows[1]["data"].(string)) != 128 {
		t.Errorf("battery frame = %v", rows[1])
	}
	if rows[2]["data"] != "0102" {
		t.Errorf("unknown frame data = %v", rows[2]["data"])
	}

	expectDecoded(t, decodedSignals(t, v, version.ID), statusAndBattery(ts))
	if n := countUpload(t, result.UploadID); n != 4 {
		t.Errorf("signals in upload = %d, want 4", n)
	}

	var list []signalInfo
	call(t, http.MethodGet, signalsVehiclePath(o, v)+"/signals", nil, owner.Token).expect(t, http.StatusOK).decode(t, &list)
	if len(list) != 4 || list[2].Name != "ecu.speed" || list[2].LastValue != 100 || list[2].CANSchemaID != version.ID {
		t.Errorf("signals = %+v", list)
	}
}

func TestFrameUploadAcceptsBinary(t *testing.T) {
	_, v, _, c, _, version := canVehicle(t)
	ts := sessionStart.UnixMicro()

	result := uploadFramesOK(t, c.APIKey, "application/octet-stream", binaryFrames(ts, statusFrame(ts), batteryFrame(ts+1000)))
	if result.Accepted != 2 || result.Rejected != 0 || result.Signals != 4 || result.Undecoded != 0 {
		t.Fatalf("result = %+v", result)
	}
	expectDecoded(t, decodedSignals(t, v, version.ID), statusAndBattery(ts))
}

func TestFrameUploadWithoutACANDatabaseStoresOnlyFrames(t *testing.T) {
	_, v, _, c, _ := connectedDevice(t)
	ts := sessionStart.UnixMicro()

	result := uploadFramesOK(t, c.APIKey, "application/json", framesJSON(t, jsonFrames(statusFrame(ts))))
	if result.Accepted != 1 || result.Signals != 0 || result.Undecoded != 1 {
		t.Fatalf("result = %+v", result)
	}
	if n := storedFrames(t, v, 1, time.Second); n != 1 {
		t.Errorf("frames = %d, want 1", n)
	}
	expectNoSignals(t, v)
}

func TestFrameUploadBeforeTheCANDatabaseIsUndecoded(t *testing.T) {
	_, v, _, c, _, _ := canVehicle(t)
	ts := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC).UnixMicro()

	result := uploadFramesOK(t, c.APIKey, "application/json", framesJSON(t, jsonFrames(statusFrame(ts))))
	if result.Accepted != 1 || result.Signals != 0 || result.Undecoded != 1 {
		t.Fatalf("result = %+v", result)
	}
	expectNoSignals(t, v)
}

func TestFrameUploadRefusesMalformedPayloads(t *testing.T) {
	_, _, _, c, _ := connectedDevice(t)
	ts := sessionStart.UnixMicro()

	uploadFrames(t, c.APIKey, "text/plain", []byte(`{"frames": []}`)).expect(t, http.StatusUnsupportedMediaType)
	uploadFrames(t, c.APIKey, "application/json", []byte(`{"frames": []}`)).expect(t, http.StatusBadRequest)
	uploadFrames(t, c.APIKey, "application/json", []byte(`{"frames": [`)).expect(t, http.StatusBadRequest)
	truncated := binaryFrames(ts, statusFrame(ts))
	uploadFrames(t, c.APIKey, "application/octet-stream", truncated[:len(truncated)-3]).expect(t, http.StatusBadRequest)
	uploadFrames(t, "", "application/json", framesJSON(t, jsonFrames(statusFrame(ts)))).expect(t, http.StatusUnauthorized)
}

func TestMQTTFramesAreDecoded(t *testing.T) {
	_, v, _, c, _, version := canVehicle(t)
	client := connectMQTT(t, c.APIKey)
	ts := sessionStart.UnixMicro()

	if _, err := client.publishRaw(t, "ingest/"+keyIDOf(c.APIKey)+"/frames", binaryFrames(ts, statusFrame(ts), batteryFrame(ts+1000)), ""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if n := storedSignals(t, v, 4); n != 4 {
		t.Fatalf("stored = %d, want 4", n)
	}
	if n := storedFrames(t, v, 2, 10*time.Second); n != 2 {
		t.Errorf("frames = %d, want 2", n)
	}
	expectDecoded(t, decodedSignals(t, v, version.ID), statusAndBattery(ts))
}

func TestMQTTInvalidFramesAreReported(t *testing.T) {
	_, v, _, c, _, _ := canVehicle(t)
	client := connectMQTT(t, c.APIKey)
	keyID := keyIDOf(c.APIKey)
	client.subscribe(t, "ingest/"+keyID+"/errors")
	ts := sessionStart.UnixMicro()

	frames := append(jsonFrames(statusFrame(ts)), map[string]any{"ts": ts + 1000, "id": 0x800, "extended": false, "data": "00"})
	if _, err := client.publishRaw(t, "ingest/"+keyID+"/frames", framesJSON(t, frames), "frames-1"); err != nil {
		t.Fatalf("publish: %v", err)
	}
	report, p := client.nextReport(t)
	if report.Kind != "invalid_frames" || report.Accepted != 1 || report.Rejected != 1 || len(report.Errors) != 1 || report.Errors[0].Index != 1 {
		t.Errorf("report = %+v", report)
	}
	if p.Properties == nil || string(p.Properties.CorrelationData) != "frames-1" {
		t.Errorf("correlation data = %+v", p.Properties)
	}
	if n := storedSignals(t, v, 2); n != 2 {
		t.Errorf("stored = %d, want 2", n)
	}
}

func TestKafkaFramesAreDecoded(t *testing.T) {
	o, v, d, c, owner, version := canVehicle(t)
	topics := enableKafka(t, o, v, d, owner)
	ts := sessionStart.UnixMicro()

	if _, err := produce(t, kafkaClient(t, deviceToken(t, c.APIKey)), topics.FramesTopic, binaryFrames(ts, statusFrame(ts), batteryFrame(ts+1000))); err != nil {
		t.Fatalf("produce to %s: %v", topics.FramesTopic, err)
	}
	if n := storedSignalsWithin(t, v, 4, kafkaWait); n != 4 {
		t.Fatalf("stored = %d, want 4", n)
	}
	if n := storedFrames(t, v, 2, 10*time.Second); n != 2 {
		t.Errorf("frames = %d, want 2", n)
	}
	expectDecoded(t, decodedSignals(t, v, version.ID), statusAndBattery(ts))
}

func TestFramesDecodeWithTheirBusCANDatabase(t *testing.T) {
	o, v, _, c, owner, primary := canVehicle(t)
	db := createCANDatabase(t, o, owner, "Inverter")
	inverter := publishDBC(t, o, db, owner, "inverter.dbc", "First", strings.ReplaceAll(statusDBC, "ECU", "Inverter"))
	data := createCANBus(t, o, v, owner, 1, "Data")
	assignCAN(t, o, v, data, owner, map[string]any{"version_id": inverter.ID, "effective_from": time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}, http.StatusCreated)
	ts := sessionStart.UnixMicro()

	frames := jsonFrames(statusFrame(ts))
	onData := jsonFrames(statusFrame(ts + 1000))[0]
	onData["bus"] = 1
	onUnknown := jsonFrames(statusFrame(ts + 2000))[0]
	onUnknown["bus"] = 2
	result := uploadFramesOK(t, c.APIKey, "application/json", framesJSON(t, append(frames, onData, onUnknown)))
	if result.Accepted != 3 || result.Signals != 4 || result.Undecoded != 1 {
		t.Fatalf("result = %+v", result)
	}

	rows := queryClickHouse(t, fmt.Sprintf(`
		SELECT name, can_schema_id FROM signal FINAL WHERE vehicle_id = '%s' ORDER BY ts, name`, v.ID))
	want := [][2]string{
		{"ecu.speed", primary.ID}, {"ecu.torque", primary.ID},
		{"inverter.speed", inverter.ID}, {"inverter.torque", inverter.ID},
	}
	if len(rows) != len(want) {
		t.Fatalf("signals = %v", rows)
	}
	for i, w := range want {
		if rows[i]["name"] != w[0] || rows[i]["can_schema_id"] != w[1] {
			t.Errorf("signal %d = %v, want %v", i, rows[i], w)
		}
	}
	busRows := queryClickHouse(t, fmt.Sprintf("SELECT toString(bus) AS bus FROM can_frame WHERE vehicle_id = '%s' ORDER BY ts", v.ID))
	if len(busRows) != 3 || busRows[0]["bus"] != "0" || busRows[1]["bus"] != "1" || busRows[2]["bus"] != "2" {
		t.Errorf("frame buses = %v", busRows)
	}
}
