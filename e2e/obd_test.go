package e2e

import (
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// obdDBC describes standard OBD-II answers as a single CAN frame holds them,
// with the length byte first.
const obdDBC = `VERSION ""

BU_: OBD

BO_ 2024 Engine: 8 OBD
 SG_ Service M : 11|4@0+ (1,0) [0|15] "" OBD
 SG_ PID m1M : 23|8@0+ (1,0) [0|255] "" OBD
 SG_ CoolantTemp m5 : 31|8@0+ (1,-40) [-40|215] "degC" OBD
 SG_ RPM m12 : 31|16@0+ (0.25,0) [0|16383.75] "rpm" OBD
 SG_ Speed m13 : 31|8@0+ (1,0) [0|255] "km/h" OBD
 SG_ PIDs01 m0 : 31|32@0+ (1,0) [0|4294967295] "" OBD

SG_MUL_VAL_ 2024 PID Service 1-1;
SG_MUL_VAL_ 2024 CoolantTemp PID 5-5;
SG_MUL_VAL_ 2024 RPM PID 12-12;
SG_MUL_VAL_ 2024 Speed PID 13-13;
SG_MUL_VAL_ 2024 PIDs01 PID 0-0;
`

// udsDBC describes whole ISO-TP payloads from an ECU behind a gateway, one of
// them longer than any CAN frame.
const udsDBC = `VERSION ""

BU_: DME

BO_ 1554 Motor: 91 DME
 SG_ Service M : 7|8@0+ (1,0) [0|255] "" DME
 SG_ DID m98M : 15|16@0+ (1,0) [0|65535] "" DME
 SG_ OilTemp m17410 : 31|16@0- (0.1,0) [-3276.8|3276.7] "degC" DME
 SG_ Boost m17411 : 31|16@0+ (0.01,0) [0|655.35] "kPa" DME
 SG_ LastCell m17411 : 727|8@0+ (1,0) [0|255] "V" DME

BA_DEF_ BO_ "TransportProtocolType" STRING ;
BA_DEF_ BO_ "IsoTpTxId" INT 0 536870911;
BA_DEF_ BO_ "IsoTpAddressing" STRING ;
BA_DEF_ BO_ "IsoTpTxAddress" INT 0 255;
BA_DEF_ BO_ "IsoTpRxAddress" INT 0 255;
BA_DEF_ SG_ "GenSigCycleTime" INT 0 600000;
BA_DEF_DEF_ "TransportProtocolType" "";
BA_ "TransportProtocolType" BO_ 1554 "ISOTP";
BA_ "IsoTpTxId" BO_ 1554 1777;
BA_ "IsoTpAddressing" BO_ 1554 "Extended";
BA_ "IsoTpTxAddress" BO_ 1554 18;
BA_ "IsoTpRxAddress" BO_ 1554 241;
BA_ "GenSigCycleTime" SG_ 1554 Boost 50;
SG_MUL_VAL_ 1554 DID Service 98-98;
SG_MUL_VAL_ 1554 OilTemp DID 17410-17410;
SG_MUL_VAL_ 1554 Boost DID 17411-17411;
SG_MUL_VAL_ 1554 LastCell DID 17411-17411;
`

type obdPlan struct {
	Databases []struct {
		Bus       int    `json:"bus"`
		BusName   string `json:"bus_name"`
		Name      string `json:"name"`
		VersionID string `json:"version_id"`
		Requests  int    `json:"request_count"`
	} `json:"databases"`
	Requests []struct {
		Bus            int    `json:"bus"`
		MessageID      uint32 `json:"message_id"`
		TxID           uint32 `json:"tx_id"`
		TxAddress      *uint8 `json:"tx_address"`
		RxAddress      *uint8 `json:"rx_address"`
		Data           string `json:"data"`
		PeriodMs       int    `json:"period_ms"`
		LengthPrefixed bool   `json:"length_prefixed"`
		Signals        []struct {
			Name string `json:"name"`
		} `json:"signals"`
	} `json:"requests"`
}

func (p obdPlan) lines() []string {
	out := []string{}
	for _, r := range p.Requests {
		address := ""
		if r.TxAddress != nil && r.RxAddress != nil {
			address = fmt.Sprintf(":%02X/%02X", *r.TxAddress, *r.RxAddress)
		}
		names := []string{}
		for _, s := range r.Signals {
			names = append(names, s.Name)
		}
		out = append(out, fmt.Sprintf("%d %X%s>%X %s every %d prefixed=%t %s",
			r.Bus, r.TxID, address, r.MessageID, r.Data, r.PeriodMs, r.LengthPrefixed, strings.Join(names, ",")))
	}
	return out
}

func expectOBDPlan(t *testing.T, o org, v vehicle, u user, want ...string) obdPlan {
	t.Helper()
	var plan obdPlan
	call(t, http.MethodGet, obdPlanPath(o, v), nil, u.Token).expect(t, http.StatusOK).decode(t, &plan)
	if got := plan.lines(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	return plan
}

func obdPlanPath(o org, v vehicle) string { return vehiclesPath(o) + "/" + v.ID + "/obd-plan" }

func assignDBC(t *testing.T, o org, v vehicle, u user, bus int, name, content string) canVersionDetail {
	t.Helper()
	version := publishDBC(t, o, createCANDatabase(t, o, u, name), u, "obd.dbc", "First", content)
	since := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	assignCAN(t, o, v, createCANBus(t, o, v, u, bus, name+" bus"), u,
		map[string]any{"version_id": version.ID, "effective_from": since}, http.StatusCreated)
	return version
}

func obdAnswer(ts int64, id uint32, data []byte) map[string]any {
	return map[string]any{"ts": ts, "id": id, "extended": false, "isotp": true, "data": hex.EncodeToString(data)}
}

func TestOBDPlanComesFromTheVehiclesCANDatabases(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")
	expectOBDPlan(t, o, v, owner)

	standard := []string{
		"0 7E0>7E8 0105 every 2000 prefixed=true obd.coolanttemp",
		"0 7E0>7E8 010C every 0 prefixed=true obd.rpm",
		"0 7E0>7E8 010D every 0 prefixed=true obd.speed",
	}
	obd := assignDBC(t, o, v, owner, 0, "OBD2", obdDBC)
	expectOBDPlan(t, o, v, owner, standard...)

	assignDBC(t, o, v, owner, 1, "Status", statusDBC)
	assignDBC(t, o, v, owner, 2, "OBD2 again", obdDBC)
	uds := assignDBC(t, o, v, owner, 3, "Engine", udsDBC)
	if len(uds.Definition.Warnings) != 0 {
		t.Errorf("warnings = %+v", uds.Definition.Warnings)
	}
	plan := expectOBDPlan(t, o, v, owner, append(standard,
		"3 6F1:12/F1>612 224402 every 2000 prefixed=false dme.oiltemp",
		"3 6F1:12/F1>612 224403 every 50 prefixed=false dme.boost,dme.lastcell",
	)...)
	if len(plan.Databases) != 2 || plan.Databases[0].VersionID != obd.ID || plan.Databases[0].Requests != 3 ||
		plan.Databases[1].VersionID != uds.ID || plan.Databases[1].Name != "Engine" || plan.Databases[1].BusName != "Engine bus" {
		t.Errorf("databases = %+v", plan.Databases)
	}

	stranger := newUser(t)
	if r := call(t, http.MethodGet, obdPlanPath(o, v), nil, stranger.Token); r.Status != http.StatusForbidden && r.Status != http.StatusNotFound {
		t.Errorf("stranger's plan = %d", r.Status)
	}
}

func TestDiagnosticMessageWithoutARequestIDIsWarnedAbout(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	content := strings.Replace(udsDBC, "BA_ \"IsoTpTxId\" BO_ 1554 1777;\n", "", 1)
	version := publishDBC(t, o, createCANDatabase(t, o, owner, "Engine"), owner, "obd.dbc", "First", content)
	if w := version.Definition.Warnings; len(w) != 1 || !strings.Contains(w[0].Message, "IsoTpTxId") {
		t.Errorf("warnings = %+v", w)
	}
}

func TestISOTPFramesAreDecoded(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	obd := assignDBC(t, o, v, owner, 0, "OBD2", obdDBC)
	ts := sessionStart.UnixMicro()

	tooLong := obdAnswer(ts+3000, 0x7E8, make([]byte, 4096))
	empty := obdAnswer(ts+4000, 0x7E8, nil)
	result := uploadFramesOK(t, c.APIKey, "application/json", framesJSON(t, []map[string]any{
		obdAnswer(ts, 0x7E8, []byte{0x41, 0x0C, 0x1A, 0xF8}),
		obdAnswer(ts+1000, 0x7E8, []byte{0x41, 0x05, 0x7B}),
		obdAnswer(ts+2000, 0x7E8, []byte{0x41, 0x0C, 0x1A}),
		tooLong, empty,
		{"ts": ts + 5000, "id": 0x7E8, "extended": false, "data": "03410d32aaaaaaaa"},
	}))
	if result.Accepted != 4 || result.Rejected != 2 || result.Undecoded != 0 ||
		len(result.Errors) != 2 || result.Errors[0].Index != 3 || result.Errors[1].Index != 4 {
		t.Fatalf("result = %+v", result)
	}
	expectDecoded(t, decodedSignals(t, v, obd.ID), []decodedSignal{
		{Name: "obd.rpm", TS: ts, Value: 1726},
		{Name: "obd.coolanttemp", TS: ts + 1000, Value: 83},
		{Name: "obd.pid", TS: ts + 5000, Value: 13},
		{Name: "obd.service", TS: ts + 5000, Value: 1},
		{Name: "obd.speed", TS: ts + 5000, Value: 50},
	})
}

func TestMQTTISOTPFramesLongerThanACANFrameAreDecoded(t *testing.T) {
	o, v, _, c, owner := connectedDevice(t)
	uds := assignDBC(t, o, v, owner, 0, "Engine", udsDBC)
	client := connectMQTT(t, c.APIKey)
	ts := sessionStart.UnixMicro()

	answer := make([]byte, 91)
	copy(answer, []byte{0x62, 0x44, 0x03, 0x27, 0x10})
	answer[90] = 42
	frames := framesJSON(t, []map[string]any{
		obdAnswer(ts, 0x612, answer),
		obdAnswer(ts+1000, 0x612, []byte{0x62, 0x44, 0x02, 0xFF, 0x9C}),
		{"ts": ts + 2000, "id": 0x612, "extended": false, "data": "6244020000000000"},
	})
	if _, err := client.publishRaw(t, "ingest/"+keyIDOf(c.APIKey)+"/frames", frames, ""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if n := storedSignals(t, v, 3); n != 3 {
		t.Fatalf("stored = %d, want 3", n)
	}
	expectDecoded(t, decodedSignals(t, v, uds.ID), []decodedSignal{
		{Name: "dme.boost", TS: ts, Value: 100},
		{Name: "dme.lastcell", TS: ts, Value: 42},
		{Name: "dme.oiltemp", TS: ts + 1000, Value: -10},
	})
	storedFrames(t, v, 3, 10*time.Second)
	rows := queryClickHouse(t, fmt.Sprintf(
		"SELECT length(data) AS n, isotp FROM can_frame FINAL WHERE vehicle_id = '%s' ORDER BY ts", v.ID))
	if len(rows) != 3 || fmt.Sprint(rows[0]["n"]) != "91" || rows[0]["isotp"] != true || rows[2]["isotp"] != false {
		t.Errorf("frames = %v", rows)
	}
}
