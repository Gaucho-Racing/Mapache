package e2e

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

const statusDBC = `VERSION ""

NS_ :

BS_:

BU_: ECU Dash

BO_ 256 Status: 8 ECU
 SG_ Speed : 0|16@1+ (0.01,0) [0|655.35] "km/h" Dash
 SG_ Torque : 23|12@0- (0.5,-10) [-1034|1013.5] "Nm" Dash

BO_ 2566844926 Battery: 64 ECU
 SG_ Mode M : 0|8@1+ (1,0) [0|1] "" Dash
 SG_ CellVoltage m0 : 8|16@1+ (0.001,0) [0|5] "V" Dash

CM_ SG_ 256 Speed "Vehicle speed";
BA_DEF_ BO_ "GenMsgCycleTime" INT 0 65535;
BA_DEF_ BO_ "VFrameFormat" ENUM "StandardCAN","ExtendedCAN","reserved","J1939PG","reserved","reserved","reserved","reserved","reserved","reserved","reserved","reserved","reserved","reserved","StandardCAN_FD","ExtendedCAN_FD";
BA_DEF_DEF_ "GenMsgCycleTime" 100;
BA_DEF_DEF_ "VFrameFormat" "StandardCAN";
BA_ "GenMsgCycleTime" BO_ 256 10;
BA_ "VFrameFormat" BO_ 2566844926 15;
VAL_ 2566844926 Mode 0 "Voltages" 1 "Temperatures";
`

type canVersion struct {
	ID           string    `json:"id"`
	DatabaseID   string    `json:"database_id"`
	Number       int       `json:"number"`
	Note         string    `json:"note"`
	Filename     string    `json:"filename"`
	NodeCount    int       `json:"node_count"`
	MessageCount int       `json:"message_count"`
	SignalCount  int       `json:"signal_count"`
	WarningCount int       `json:"warning_count"`
	CreatedBy    *string   `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
}

type canDatabase struct {
	ID           string       `json:"id"`
	OrgID        string       `json:"org_id"`
	Name         string       `json:"name"`
	Description  string       `json:"description"`
	Latest       *canVersion  `json:"latest_version"`
	VersionCount int          `json:"version_count"`
	VehicleIDs   []string     `json:"vehicle_ids"`
	Versions     []canVersion `json:"versions"`
}

type canSignal struct {
	Name              string   `json:"name"`
	StartBit          int      `json:"start_bit"`
	Size              int      `json:"size"`
	ByteOrder         string   `json:"byte_order"`
	Signed            bool     `json:"signed"`
	Factor            float64  `json:"factor"`
	Offset            float64  `json:"offset"`
	Unit              string   `json:"unit"`
	Comment           string   `json:"comment"`
	Multiplexer       bool     `json:"multiplexer"`
	Decodable         bool     `json:"decodable"`
	MultiplexValue    *uint64  `json:"multiplex_value"`
	Receivers         []string `json:"receivers"`
	ValueDescriptions []struct {
		Value       int64  `json:"value"`
		Description string `json:"description"`
	} `json:"value_descriptions"`
}

type canMessage struct {
	ID          uint32      `json:"id"`
	Extended    bool        `json:"extended"`
	Name        string      `json:"name"`
	Size        int         `json:"size"`
	Transmitter string      `json:"transmitter"`
	CycleTime   *int64      `json:"cycle_time_ms"`
	FD          bool        `json:"fd"`
	Signals     []canSignal `json:"signals"`
}

type canVersionDetail struct {
	canVersion
	Database   canDatabase `json:"database"`
	VehicleIDs []string    `json:"vehicle_ids"`
	Definition struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
		Messages []canMessage `json:"messages"`
		Warnings []struct {
			Line    int    `json:"line"`
			Message string `json:"message"`
		} `json:"warnings"`
	} `json:"definition"`
}

type canAssignment struct {
	ID            string      `json:"id"`
	VehicleID     string      `json:"vehicle_id"`
	VersionID     string      `json:"version_id"`
	EffectiveFrom time.Time   `json:"effective_from"`
	State         string      `json:"state"`
	Version       canVersion  `json:"version"`
	Database      canDatabase `json:"database"`
}

func canDatabasesPath(o org) string { return "/api/core/orgs/" + o.ID + "/can-databases" }

func canAssignmentsPath(o org, v vehicle) string {
	return vehiclesPath(o) + "/" + v.ID + "/can-databases"
}

func createCANDatabase(t *testing.T, o org, u user, name string) canDatabase {
	t.Helper()
	var d canDatabase
	call(t, http.MethodPost, canDatabasesPath(o), map[string]string{"name": name}, u.Token).
		expect(t, http.StatusCreated).decode(t, &d)
	return d
}

func uploadDBC(t *testing.T, o org, d canDatabase, u user, filename, note, content string) response {
	t.Helper()
	query := url.Values{"filename": {filename}, "note": {note}}
	path := canDatabasesPath(o) + "/" + d.ID + "/versions?" + query.Encode()
	return do(t, http.MethodPost, path, "application/octet-stream", bytes.NewReader([]byte(content)), u.Token)
}

func TestCANDatabaseVersions(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)

	d := createCANDatabase(t, o, owner, "GR26")
	if !strings.HasPrefix(d.ID, "cdb_") || d.OrgID != o.ID || d.Latest != nil || d.VersionCount != 0 || len(d.Versions) != 0 {
		t.Errorf("created database = %+v", d)
	}
	call(t, http.MethodPost, canDatabasesPath(o), map[string]string{"name": "gr26"}, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPost, canDatabasesPath(o), map[string]string{"name": "  "}, owner.Token).expect(t, http.StatusBadRequest)

	var v1 canVersionDetail
	uploadDBC(t, o, d, owner, `C:\exports\gr26.dbc`, "Initial import", statusDBC).expect(t, http.StatusCreated).decode(t, &v1)
	if !strings.HasPrefix(v1.ID, "cdv_") || v1.Number != 1 || v1.Filename != "gr26.dbc" || v1.Note != "Initial import" {
		t.Errorf("version 1 = %+v", v1.canVersion)
	}
	if v1.NodeCount != 2 || v1.MessageCount != 2 || v1.SignalCount != 4 || v1.WarningCount != 0 {
		t.Errorf("version 1 counts = %+v", v1.canVersion)
	}

	var got canVersionDetail
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID+"/versions/"+v1.ID, nil, owner.Token).expect(t, http.StatusOK).decode(t, &got)
	if got.Database.ID != d.ID || len(got.Definition.Messages) != 2 || len(got.Definition.Nodes) != 2 {
		t.Fatalf("version detail = %+v", got)
	}
	status, battery := got.Definition.Messages[0], got.Definition.Messages[1]
	if status.ID != 256 || status.Extended || status.Size != 8 || status.Transmitter != "ECU" || status.CycleTime == nil || *status.CycleTime != 10 || status.FD {
		t.Errorf("Status = %+v", status)
	}
	speed, torque := status.Signals[0], status.Signals[1]
	if speed.Name != "Speed" || speed.Size != 16 || speed.ByteOrder != "little_endian" || speed.Factor != 0.01 || speed.Unit != "km/h" || speed.Comment != "Vehicle speed" {
		t.Errorf("Speed = %+v", speed)
	}
	if torque.ByteOrder != "big_endian" || !torque.Signed || torque.Offset != -10 {
		t.Errorf("Torque = %+v", torque)
	}
	if battery.ID != 0x18FEF1FE || !battery.Extended || !battery.FD || battery.Size != 64 || *battery.CycleTime != 100 {
		t.Errorf("Battery = %+v", battery)
	}
	mode, cell := battery.Signals[0], battery.Signals[1]
	if !mode.Multiplexer || len(mode.ValueDescriptions) != 2 || mode.ValueDescriptions[1].Description != "Temperatures" {
		t.Errorf("Mode = %+v", mode)
	}
	if cell.MultiplexValue == nil || *cell.MultiplexValue != 0 {
		t.Errorf("CellVoltage = %+v", cell)
	}

	uploadDBC(t, o, d, owner, "gr26.dbc", "", statusDBC).expect(t, http.StatusConflict)

	withWarning := statusDBC + "BO_ 512 Lights: 1 Unknown\n"
	var v2 canVersionDetail
	uploadDBC(t, o, d, owner, "gr26.dbc", "", withWarning).expect(t, http.StatusCreated).decode(t, &v2)
	if v2.Number != 2 || v2.WarningCount != 1 || len(v2.Definition.Warnings) != 1 || v2.Definition.Warnings[0].Line != 25 {
		t.Errorf("version 2 = %+v warnings %+v", v2.canVersion, v2.Definition.Warnings)
	}

	var file struct {
		Filename string `json:"filename"`
		Content  []byte `json:"content"`
	}
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID+"/versions/"+v2.ID+"/file", nil, owner.Token).expect(t, http.StatusOK).decode(t, &file)
	if file.Filename != "gr26.dbc" || string(file.Content) != withWarning {
		t.Errorf("file = %q, %d bytes", file.Filename, len(file.Content))
	}

	var detail canDatabase
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID, nil, owner.Token).expect(t, http.StatusOK).decode(t, &detail)
	if detail.VersionCount != 2 || detail.Latest == nil || detail.Latest.ID != v2.ID || len(detail.Versions) != 2 || detail.Versions[0].Number != 2 {
		t.Errorf("database = %+v", detail)
	}

	call(t, http.MethodPatch, canDatabasesPath(o)+"/"+d.ID, map[string]string{"name": "GR26 primary", "description": "Primary bus"}, owner.Token).
		expect(t, http.StatusOK).decode(t, &detail)
	if detail.Name != "GR26 primary" || detail.Description != "Primary bus" {
		t.Errorf("renamed database = %+v", detail)
	}

	var list []canDatabase
	call(t, http.MethodGet, canDatabasesPath(o), nil, owner.Token).expect(t, http.StatusOK).decode(t, &list)
	if len(list) != 1 || list[0].ID != d.ID || list[0].Latest.Number != 2 {
		t.Errorf("list = %+v", list)
	}

	call(t, http.MethodDelete, canDatabasesPath(o)+"/"+d.ID+"/versions/"+v2.ID, nil, owner.Token).expect(t, http.StatusNoContent)
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID+"/versions/"+v2.ID, nil, owner.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodDelete, canDatabasesPath(o)+"/"+d.ID, nil, owner.Token).expect(t, http.StatusNoContent)
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID, nil, owner.Token).expect(t, http.StatusNotFound)
}

func TestInvalidDBCFilesAreRejected(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	d := createCANDatabase(t, o, owner, "GR26")

	var problem struct {
		Message  string `json:"message"`
		Problems []struct {
			Line    int    `json:"line"`
			Message string `json:"message"`
		} `json:"problems"`
	}
	resp := uploadDBC(t, o, d, owner, "bad.dbc", "", "BU_: ECU\nBO_ 1 Status 8 ECU\n").expect(t, http.StatusUnprocessableEntity)
	resp.decode(t, &problem)
	if len(problem.Problems) != 1 || problem.Problems[0].Line != 2 || !strings.Contains(problem.Message, "not a valid DBC file") {
		t.Errorf("syntax problem = %+v", problem)
	}

	duplicateID := "BU_: ECU\nBO_ 1 A: 8 ECU\nBO_ 1 B: 8 ECU\n SG_ S : 60|8@1+ (1,0) [0|0] \"\" ECU\n"
	uploadDBC(t, o, d, owner, "bad.dbc", "", duplicateID).expect(t, http.StatusUnprocessableEntity).decode(t, &problem)
	if len(problem.Problems) != 1 || problem.Problems[0].Line != 3 {
		t.Errorf("validation problems = %+v", problem)
	}

	var flagged canVersionDetail
	pastTheEnd := "BU_: ECU\nBO_ 1 A: 1 ECU\n SG_ Fine : 0|8@1+ (1,0) [0|0] \"\" ECU\n SG_ Late : 8|8@1+ (1,0) [0|0] \"\" ECU\n"
	uploadDBC(t, o, d, owner, "flagged.dbc", "", pastTheEnd).expect(t, http.StatusCreated).decode(t, &flagged)
	signals := flagged.Definition.Messages[0].Signals
	if flagged.WarningCount != 1 || !signals[0].Decodable || signals[1].Decodable {
		t.Errorf("signal past the end = %+v, warnings %d", signals, flagged.WarningCount)
	}

	uploadDBC(t, o, d, owner, "empty.dbc", "", "").expect(t, http.StatusBadRequest)
	uploadDBC(t, o, d, owner, "big.dbc", "", strings.Repeat("x", 10<<20+1)).expect(t, http.StatusRequestEntityTooLarge)

	var detail canDatabase
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID, nil, owner.Token).expect(t, http.StatusOK).decode(t, &detail)
	if detail.VersionCount != 1 {
		t.Errorf("rejected files were stored: %+v", detail)
	}
}

func TestVehicleCANAssignments(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")
	d := createCANDatabase(t, o, owner, "GR26")
	var v1, v2 canVersionDetail
	uploadDBC(t, o, d, owner, "gr26.dbc", "", statusDBC).expect(t, http.StatusCreated).decode(t, &v1)
	uploadDBC(t, o, d, owner, "gr26.dbc", "", statusDBC+"\n// tweak\n").expect(t, http.StatusCreated).decode(t, &v2)

	var assignments []canAssignment
	call(t, http.MethodGet, canAssignmentsPath(o, v), nil, owner.Token).expect(t, http.StatusOK).decode(t, &assignments)
	if len(assignments) != 0 {
		t.Fatalf("new vehicle assignments = %+v", assignments)
	}

	since := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	call(t, http.MethodPost, canAssignmentsPath(o, v), map[string]any{"version_id": v1.ID, "effective_from": since}, owner.Token).
		expect(t, http.StatusCreated)
	call(t, http.MethodPost, canAssignmentsPath(o, v), map[string]any{"version_id": v2.ID}, owner.Token).
		expect(t, http.StatusCreated).decode(t, &assignments)
	if len(assignments) != 2 || assignments[0].VersionID != v2.ID || assignments[1].VersionID != v1.ID || !assignments[1].EffectiveFrom.Equal(since) {
		t.Fatalf("assignments = %+v", assignments)
	}
	if assignments[0].State != "current" || assignments[1].State != "past" {
		t.Errorf("states = %s, %s", assignments[0].State, assignments[1].State)
	}
	if assignments[0].Version.Number != 2 || assignments[0].Database.ID != d.ID || time.Since(assignments[0].EffectiveFrom) > time.Minute {
		t.Errorf("latest assignment = %+v", assignments[0])
	}

	call(t, http.MethodPost, canAssignmentsPath(o, v), map[string]any{"version_id": v2.ID, "effective_from": since}, owner.Token).
		expect(t, http.StatusConflict)
	var scheduled []canAssignment
	call(t, http.MethodPost, canAssignmentsPath(o, v), map[string]any{"version_id": v1.ID, "effective_from": time.Now().Add(time.Hour)}, owner.Token).
		expect(t, http.StatusCreated).decode(t, &scheduled)
	if len(scheduled) != 3 || scheduled[0].State != "scheduled" || scheduled[1].State != "current" {
		t.Errorf("with a scheduled version = %+v", scheduled)
	}
	call(t, http.MethodDelete, canAssignmentsPath(o, v)+"/"+scheduled[0].ID, nil, owner.Token).expect(t, http.StatusOK)
	call(t, http.MethodPost, canAssignmentsPath(o, v), map[string]any{"version_id": "cdv_missing"}, owner.Token).
		expect(t, http.StatusBadRequest)

	var detail canVersionDetail
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID+"/versions/"+v1.ID, nil, owner.Token).expect(t, http.StatusOK).decode(t, &detail)
	if len(detail.VehicleIDs) != 1 || detail.VehicleIDs[0] != v.ID {
		t.Errorf("version vehicles = %v", detail.VehicleIDs)
	}

	call(t, http.MethodDelete, canDatabasesPath(o)+"/"+d.ID+"/versions/"+v1.ID, nil, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodDelete, canDatabasesPath(o)+"/"+d.ID, nil, owner.Token).expect(t, http.StatusConflict)

	other := newUser(t)
	otherOrg := createOrg(t, other)
	otherVehicle := createVehicle(t, otherOrg, other, "GR26", "gr26")
	call(t, http.MethodPost, canAssignmentsPath(otherOrg, otherVehicle), map[string]any{"version_id": v1.ID}, other.Token).
		expect(t, http.StatusBadRequest)

	call(t, http.MethodDelete, canAssignmentsPath(o, v)+"/"+assignments[1].ID, nil, owner.Token).
		expect(t, http.StatusOK).decode(t, &assignments)
	if len(assignments) != 1 || assignments[0].VersionID != v2.ID {
		t.Errorf("after removal = %+v", assignments)
	}
	call(t, http.MethodDelete, canDatabasesPath(o)+"/"+d.ID+"/versions/"+v1.ID, nil, owner.Token).expect(t, http.StatusNoContent)

	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	call(t, http.MethodPost, canAssignmentsPath(o, v), map[string]any{"version_id": v2.ID}, owner.Token).expect(t, http.StatusConflict)
}

func TestCANDatabaseAccess(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	admin := join(t, o, owner, roles["Admin"].ID)
	member := join(t, o, owner, roles["Member"].ID)
	outsider := newUser(t)
	v := createVehicle(t, o, owner, "GR26", "gr26")

	d := createCANDatabase(t, o, admin, "GR26")
	var version canVersionDetail
	uploadDBC(t, o, d, admin, "gr26.dbc", "", statusDBC).expect(t, http.StatusCreated).decode(t, &version)
	call(t, http.MethodPost, canAssignmentsPath(o, v), map[string]any{"version_id": version.ID}, admin.Token).expect(t, http.StatusCreated)

	call(t, http.MethodGet, canDatabasesPath(o), nil, member.Token).expect(t, http.StatusOK)
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID+"/versions/"+version.ID, nil, member.Token).expect(t, http.StatusOK)
	call(t, http.MethodGet, canAssignmentsPath(o, v), nil, member.Token).expect(t, http.StatusOK)
	call(t, http.MethodPost, canDatabasesPath(o), map[string]string{"name": "Mine"}, member.Token).expect(t, http.StatusForbidden)
	uploadDBC(t, o, d, member, "gr26.dbc", "", statusDBC+" ").expect(t, http.StatusForbidden)
	call(t, http.MethodPost, canAssignmentsPath(o, v), map[string]any{"version_id": version.ID}, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodDelete, canDatabasesPath(o)+"/"+d.ID, nil, member.Token).expect(t, http.StatusForbidden)

	call(t, http.MethodGet, canDatabasesPath(o), nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID+"/versions/"+version.ID+"/file", nil, outsider.Token).expect(t, http.StatusNotFound)
}
