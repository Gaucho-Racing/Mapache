package e2e

import (
	"net/http"
	"slices"
	"strconv"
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
	ProposalID   *string   `json:"proposal_id"`
	CreatedBy    *string   `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
}

type canReviewRules struct {
	RequiredApprovals     int    `json:"required_approvals"`
	DismissStaleApprovals bool   `json:"dismiss_stale_approvals"`
	RequireUpToDate       bool   `json:"require_up_to_date"`
	Source                string `json:"source"`
}

type canProposal struct {
	ID            string  `json:"id"`
	Number        int     `json:"number"`
	Title         string  `json:"title"`
	Status        string  `json:"status"`
	VersionID     *string `json:"version_id"`
	RevisionCount int     `json:"revision_count"`
	Current       struct {
		ID            string  `json:"id"`
		Number        int     `json:"number"`
		BaseVersionID *string `json:"base_version_id"`
	} `json:"current_revision"`
	Checks struct {
		RequiredApprovals  int      `json:"required_approvals"`
		ApprovedBy         []string `json:"approved_by"`
		ChangesRequestedBy []string `json:"changes_requested_by"`
		Outdated           bool     `json:"outdated"`
		Blockers           []string `json:"blockers"`
		Mergeable          bool     `json:"mergeable"`
	} `json:"checks"`
	Reviews []struct {
		ReviewerID string `json:"reviewer_id"`
		State      string `json:"state"`
		Body       string `json:"body"`
	} `json:"reviews"`
	Rules canReviewRules `json:"review_rules"`
}

type canDatabase struct {
	ID           string         `json:"id"`
	OrgID        string         `json:"org_id"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	Latest       *canVersion    `json:"latest_version"`
	VersionCount int            `json:"version_count"`
	OpenCount    int            `json:"open_proposal_count"`
	VehicleIDs   []string       `json:"vehicle_ids"`
	Versions     []canVersion   `json:"versions"`
	Rules        canReviewRules `json:"review_rules"`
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

type canBus struct {
	ID          string          `json:"id"`
	VehicleID   string          `json:"vehicle_id"`
	Number      int             `json:"number"`
	Name        string          `json:"name"`
	Assignments []canAssignment `json:"assignments"`
}

func canBusesPath(o org, v vehicle) string { return vehiclesPath(o) + "/" + v.ID + "/can-buses" }

func canBusDatabasesPath(o org, v vehicle, b canBus) string {
	return canBusesPath(o, v) + "/" + b.ID + "/databases"
}

func busNumbered(t *testing.T, buses []canBus, number int) canBus {
	t.Helper()
	for _, b := range buses {
		if b.Number == number {
			return b
		}
	}
	t.Fatalf("no bus %d in %+v", number, buses)
	return canBus{}
}

func createCANBus(t *testing.T, o org, v vehicle, u user, number int, name string) canBus {
	t.Helper()
	var buses []canBus
	call(t, http.MethodPost, canBusesPath(o, v), map[string]any{"number": number, "name": name}, u.Token).
		expect(t, http.StatusCreated).decode(t, &buses)
	return busNumbered(t, buses, number)
}

func assignCAN(t *testing.T, o org, v vehicle, b canBus, u user, body map[string]any, status int) []canBus {
	t.Helper()
	var buses []canBus
	r := call(t, http.MethodPost, canBusDatabasesPath(o, v, b), body, u.Token).expect(t, status)
	if status == http.StatusCreated {
		r.decode(t, &buses)
	}
	return buses
}

func createCANDatabase(t *testing.T, o org, u user, name string) canDatabase {
	t.Helper()
	var d canDatabase
	call(t, http.MethodPost, canDatabasesPath(o), map[string]string{"name": name}, u.Token).
		expect(t, http.StatusCreated).decode(t, &d)
	return d
}

func proposalsPath(o org, d canDatabase) string {
	return canDatabasesPath(o) + "/" + d.ID + "/proposals"
}

func proposalPath(o org, d canDatabase, p canProposal) string {
	return proposalsPath(o, d) + "/" + strconv.Itoa(p.Number)
}

func proposeDBC(t *testing.T, o org, d canDatabase, u user, filename, title, content string) response {
	t.Helper()
	body := map[string]any{"title": title, "filename": filename, "content": []byte(content)}
	return call(t, http.MethodPost, proposalsPath(o, d), body, u.Token)
}

func propose(t *testing.T, o org, d canDatabase, u user, title, content string) canProposal {
	t.Helper()
	var p canProposal
	proposeDBC(t, o, d, u, "gr26.dbc", title, content).expect(t, http.StatusCreated).decode(t, &p)
	return p
}

func review(t *testing.T, o org, d canDatabase, p canProposal, u user, state, body string) response {
	t.Helper()
	return call(t, http.MethodPost, proposalPath(o, d, p)+"/reviews", map[string]string{"state": state, "body": body}, u.Token)
}

func merge(t *testing.T, o org, d canDatabase, p canProposal, u user, bypass bool) response {
	t.Helper()
	return call(t, http.MethodPost, proposalPath(o, d, p)+"/merge", map[string]bool{"bypass": bypass}, u.Token)
}

// publishDBC proposes a file and merges it past review, for tests about
// versions rather than review.
func publishDBC(t *testing.T, o org, d canDatabase, u user, filename, title, content string) canVersionDetail {
	t.Helper()
	var p canProposal
	proposeDBC(t, o, d, u, filename, title, content).expect(t, http.StatusCreated).decode(t, &p)
	merge(t, o, d, p, u, true).expect(t, http.StatusOK).decode(t, &p)
	if p.Status != "merged" || p.VersionID == nil {
		t.Fatalf("merged proposal = %+v", p)
	}
	var v canVersionDetail
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID+"/versions/"+*p.VersionID, nil, u.Token).expect(t, http.StatusOK).decode(t, &v)
	return v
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

	v1 := publishDBC(t, o, d, owner, `C:\exports\gr26.dbc`, "Initial import", statusDBC)
	if !strings.HasPrefix(v1.ID, "cdv_") || v1.Number != 1 || v1.Filename != "gr26.dbc" || v1.Note != "Initial import" || v1.ProposalID == nil {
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

	proposeDBC(t, o, d, owner, "gr26.dbc", "Same again", statusDBC).expect(t, http.StatusConflict)

	withWarning := statusDBC + "BO_ 512 Lights: 1 Unknown\n"
	v2 := publishDBC(t, o, d, owner, "gr26.dbc", "Add lights", withWarning)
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
	resp := proposeDBC(t, o, d, owner, "bad.dbc", "Bad", "BU_: ECU\nBO_ 1 Status 8 ECU\n").expect(t, http.StatusUnprocessableEntity)
	resp.decode(t, &problem)
	if len(problem.Problems) != 1 || problem.Problems[0].Line != 2 || !strings.Contains(problem.Message, "not a valid DBC file") {
		t.Errorf("syntax problem = %+v", problem)
	}

	duplicateID := "BU_: ECU\nBO_ 1 A: 8 ECU\nBO_ 1 B: 8 ECU\n SG_ S : 60|8@1+ (1,0) [0|0] \"\" ECU\n"
	proposeDBC(t, o, d, owner, "bad.dbc", "Bad", duplicateID).expect(t, http.StatusUnprocessableEntity).decode(t, &problem)
	if len(problem.Problems) != 1 || problem.Problems[0].Line != 3 {
		t.Errorf("validation problems = %+v", problem)
	}

	pastTheEnd := "BU_: ECU\nBO_ 1 A: 1 ECU\n SG_ Fine : 0|8@1+ (1,0) [0|0] \"\" ECU\n SG_ Late : 8|8@1+ (1,0) [0|0] \"\" ECU\n"
	flagged := publishDBC(t, o, d, owner, "flagged.dbc", "Flagged", pastTheEnd)
	signals := flagged.Definition.Messages[0].Signals
	if flagged.WarningCount != 1 || !signals[0].Decodable || signals[1].Decodable {
		t.Errorf("signal past the end = %+v, warnings %d", signals, flagged.WarningCount)
	}

	proposeDBC(t, o, d, owner, "empty.dbc", "Empty", "").expect(t, http.StatusBadRequest)
	proposeDBC(t, o, d, owner, "big.dbc", "Big", strings.Repeat("x", 10<<20+1)).expect(t, http.StatusRequestEntityTooLarge)
	proposeDBC(t, o, d, owner, "big.dbc", "Big", strings.Repeat("x", 11<<20)).expect(t, http.StatusRequestEntityTooLarge)

	var detail canDatabase
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID, nil, owner.Token).expect(t, http.StatusOK).decode(t, &detail)
	if detail.VersionCount != 1 {
		t.Errorf("rejected files were stored: %+v", detail)
	}
}

func TestVehicleCANBuses(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")

	var buses []canBus
	call(t, http.MethodGet, canBusesPath(o, v), nil, owner.Token).expect(t, http.StatusOK).decode(t, &buses)
	if len(buses) != 0 {
		t.Fatalf("new vehicle buses = %+v", buses)
	}

	primary := createCANBus(t, o, v, owner, 0, "Primary")
	data := createCANBus(t, o, v, owner, 1, "Data")
	if primary.VehicleID != v.ID || len(primary.Assignments) != 0 || data.Name != "Data" {
		t.Errorf("buses = %+v, %+v", primary, data)
	}
	call(t, http.MethodPost, canBusesPath(o, v), map[string]any{"number": 1, "name": "Other"}, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPost, canBusesPath(o, v), map[string]any{"number": 2, "name": "primary"}, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPost, canBusesPath(o, v), map[string]any{"number": 256, "name": "Big"}, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, canBusesPath(o, v), map[string]any{"number": 2, "name": " "}, owner.Token).expect(t, http.StatusBadRequest)
	call(t, http.MethodPost, canBusesPath(o, v), map[string]any{"name": "Missing"}, owner.Token).expect(t, http.StatusBadRequest)

	call(t, http.MethodPatch, canBusesPath(o, v)+"/"+data.ID, map[string]any{"name": "Chassis"}, owner.Token).
		expect(t, http.StatusOK).decode(t, &buses)
	if busNumbered(t, buses, 1).Name != "Chassis" {
		t.Errorf("renamed = %+v", buses)
	}
	call(t, http.MethodPatch, canBusesPath(o, v)+"/"+data.ID, map[string]any{"name": "Primary"}, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodPatch, canBusesPath(o, v)+"/"+data.ID, map[string]any{"name": "X", "number": 3}, owner.Token).expect(t, http.StatusBadRequest)

	d := createCANDatabase(t, o, owner, "GR26")
	version := publishDBC(t, o, d, owner, "gr26.dbc", "First", statusDBC)
	buses = assignCAN(t, o, v, data, owner, map[string]any{"version_id": version.ID}, http.StatusCreated)
	if a := busNumbered(t, buses, 1).Assignments; len(a) != 1 || a[0].State != "current" || len(busNumbered(t, buses, 0).Assignments) != 0 {
		t.Errorf("assigned to bus 1 = %+v", buses)
	}

	call(t, http.MethodDelete, canBusesPath(o, v)+"/"+data.ID, nil, owner.Token).expect(t, http.StatusOK).decode(t, &buses)
	if len(buses) != 1 || buses[0].ID != primary.ID {
		t.Errorf("after deleting bus 1 = %+v", buses)
	}
	call(t, http.MethodDelete, canDatabasesPath(o)+"/"+d.ID+"/versions/"+version.ID, nil, owner.Token).expect(t, http.StatusNoContent)
	call(t, http.MethodDelete, canBusesPath(o, v)+"/"+data.ID, nil, owner.Token).expect(t, http.StatusNotFound)

	other := createVehicle(t, o, owner, "GR25", "gr25")
	call(t, http.MethodPost, canBusDatabasesPath(o, other, primary), map[string]any{"version_id": version.ID}, owner.Token).expect(t, http.StatusNotFound)

	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	call(t, http.MethodPost, canBusesPath(o, v), map[string]any{"number": 2, "name": "Late"}, owner.Token).expect(t, http.StatusConflict)
	call(t, http.MethodDelete, canBusesPath(o, v)+"/"+primary.ID, nil, owner.Token).expect(t, http.StatusConflict)
}

func TestVehicleCANAssignments(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	v := createVehicle(t, o, owner, "GR26", "gr26")
	bus := createCANBus(t, o, v, owner, 0, "Primary")
	d := createCANDatabase(t, o, owner, "GR26")
	v1 := publishDBC(t, o, d, owner, "gr26.dbc", "First", statusDBC)
	v2 := publishDBC(t, o, d, owner, "gr26.dbc", "Second", statusDBC+"\n// tweak\n")

	since := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	assignCAN(t, o, v, bus, owner, map[string]any{"version_id": v1.ID, "effective_from": since}, http.StatusCreated)
	assignments := busNumbered(t, assignCAN(t, o, v, bus, owner, map[string]any{"version_id": v2.ID}, http.StatusCreated), 0).Assignments
	if len(assignments) != 2 || assignments[0].VersionID != v2.ID || assignments[1].VersionID != v1.ID || !assignments[1].EffectiveFrom.Equal(since) {
		t.Fatalf("assignments = %+v", assignments)
	}
	if assignments[0].State != "current" || assignments[1].State != "past" {
		t.Errorf("states = %s, %s", assignments[0].State, assignments[1].State)
	}
	if assignments[0].Version.Number != 2 || assignments[0].Database.ID != d.ID || time.Since(assignments[0].EffectiveFrom) > time.Minute {
		t.Errorf("latest assignment = %+v", assignments[0])
	}

	assignCAN(t, o, v, bus, owner, map[string]any{"version_id": v2.ID, "effective_from": since}, http.StatusConflict)
	second := createCANBus(t, o, v, owner, 1, "Data")
	assignCAN(t, o, v, second, owner, map[string]any{"version_id": v2.ID, "effective_from": since}, http.StatusCreated)

	scheduled := busNumbered(t, assignCAN(t, o, v, bus, owner, map[string]any{"version_id": v1.ID, "effective_from": time.Now().Add(time.Hour)}, http.StatusCreated), 0).Assignments
	if len(scheduled) != 3 || scheduled[0].State != "scheduled" || scheduled[1].State != "current" {
		t.Errorf("with a scheduled version = %+v", scheduled)
	}
	call(t, http.MethodDelete, canBusDatabasesPath(o, v, bus)+"/"+scheduled[0].ID, nil, owner.Token).expect(t, http.StatusOK)
	call(t, http.MethodDelete, canBusDatabasesPath(o, v, second)+"/"+assignments[0].ID, nil, owner.Token).expect(t, http.StatusNotFound)
	assignCAN(t, o, v, bus, owner, map[string]any{"version_id": "cdv_missing"}, http.StatusBadRequest)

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
	otherBus := createCANBus(t, otherOrg, otherVehicle, other, 0, "Primary")
	assignCAN(t, otherOrg, otherVehicle, otherBus, other, map[string]any{"version_id": v1.ID}, http.StatusBadRequest)

	var buses []canBus
	call(t, http.MethodDelete, canBusDatabasesPath(o, v, bus)+"/"+assignments[1].ID, nil, owner.Token).
		expect(t, http.StatusOK).decode(t, &buses)
	if a := busNumbered(t, buses, 0).Assignments; len(a) != 1 || a[0].VersionID != v2.ID {
		t.Errorf("after removal = %+v", a)
	}
	call(t, http.MethodDelete, canDatabasesPath(o)+"/"+d.ID+"/versions/"+v1.ID, nil, owner.Token).expect(t, http.StatusNoContent)

	call(t, http.MethodPost, vehiclesPath(o)+"/"+v.ID+"/archive", nil, owner.Token).expect(t, http.StatusOK)
	assignCAN(t, o, v, bus, owner, map[string]any{"version_id": v2.ID}, http.StatusConflict)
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
	version := publishDBC(t, o, d, admin, "gr26.dbc", "First", statusDBC)
	bus := createCANBus(t, o, v, admin, 0, "Primary")
	assignCAN(t, o, v, bus, admin, map[string]any{"version_id": version.ID}, http.StatusCreated)

	call(t, http.MethodGet, canDatabasesPath(o), nil, member.Token).expect(t, http.StatusOK)
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID+"/versions/"+version.ID, nil, member.Token).expect(t, http.StatusOK)
	call(t, http.MethodGet, canBusesPath(o, v), nil, member.Token).expect(t, http.StatusOK)
	call(t, http.MethodPost, canDatabasesPath(o), map[string]string{"name": "Mine"}, member.Token).expect(t, http.StatusForbidden)
	proposeDBC(t, o, d, member, "gr26.dbc", "Mine", statusDBC+" ").expect(t, http.StatusForbidden)
	assignCAN(t, o, v, bus, member, map[string]any{"version_id": version.ID}, http.StatusForbidden)
	call(t, http.MethodPost, canBusesPath(o, v), map[string]any{"number": 1, "name": "Data"}, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodDelete, canBusesPath(o, v)+"/"+bus.ID, nil, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodDelete, canDatabasesPath(o)+"/"+d.ID, nil, member.Token).expect(t, http.StatusForbidden)

	call(t, http.MethodGet, canDatabasesPath(o), nil, outsider.Token).expect(t, http.StatusNotFound)
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID+"/versions/"+version.ID+"/file", nil, outsider.Token).expect(t, http.StatusNotFound)
}

func TestCANProposalReviews(t *testing.T) {
	owner := newUser(t)
	o := createOrg(t, owner)
	roles := rolesOf(t, o, owner)
	first := join(t, o, owner, roles["Admin"].ID)
	second := join(t, o, owner, roles["Admin"].ID)
	member := join(t, o, owner, roles["Member"].ID)
	var editorRole role
	call(t, http.MethodPost, "/api/core/orgs/"+o.ID+"/roles", map[string]any{"name": "CAN editor", "permissions": []string{"can.manage"}}, owner.Token).
		expect(t, http.StatusCreated).decode(t, &editorRole)
	editor := join(t, o, owner, editorRole.ID)
	d := createCANDatabase(t, o, owner, "GR26")

	p := propose(t, o, d, editor, "Initial import", statusDBC)
	if p.Number != 1 || p.Status != "open" || p.Current.BaseVersionID != nil || p.Checks.Mergeable || p.Checks.Outdated ||
		p.Checks.RequiredApprovals != 1 || p.Rules.Source != "default" || len(p.Checks.Blockers) != 1 {
		t.Fatalf("new proposal = %+v", p)
	}
	var blocked struct {
		Blockers []string `json:"blockers"`
	}
	merge(t, o, d, p, editor, false).expect(t, http.StatusConflict).decode(t, &blocked)
	if len(blocked.Blockers) != 1 {
		t.Errorf("blockers = %v", blocked.Blockers)
	}
	merge(t, o, d, p, editor, true).expect(t, http.StatusForbidden)

	review(t, o, d, p, editor, "approved", "").expect(t, http.StatusForbidden)
	review(t, o, d, p, member, "approved", "").expect(t, http.StatusForbidden)
	review(t, o, d, p, member, "commented", "  ").expect(t, http.StatusBadRequest)
	review(t, o, d, p, member, "commented", "Looks right to me").expect(t, http.StatusCreated)
	review(t, o, d, p, first, "changes_requested", "Torque offset looks wrong").expect(t, http.StatusCreated)
	review(t, o, d, p, second, "approved", "").expect(t, http.StatusCreated).decode(t, &p)
	if p.Checks.Mergeable || !slices.Equal(p.Checks.ChangesRequestedBy, []string{first.ID}) || !slices.Equal(p.Checks.ApprovedBy, []string{second.ID}) {
		t.Errorf("with a change request = %+v", p.Checks)
	}
	review(t, o, d, p, first, "approved", "Never mind").expect(t, http.StatusCreated).decode(t, &p)
	if !p.Checks.Mergeable || len(p.Checks.ApprovedBy) != 2 || len(p.Reviews) != 4 {
		t.Fatalf("approved proposal = %+v", p)
	}
	merge(t, o, d, p, editor, false).expect(t, http.StatusOK).decode(t, &p)
	if p.Status != "merged" || p.VersionID == nil {
		t.Fatalf("merged = %+v", p)
	}
	merge(t, o, d, p, editor, false).expect(t, http.StatusConflict)
	review(t, o, d, p, first, "approved", "").expect(t, http.StatusConflict)

	second2 := propose(t, o, d, editor, "Add lights", statusDBC+"BO_ 512 Lights: 1 ECU\n")
	third := propose(t, o, d, editor, "Add horn", statusDBC+"BO_ 513 Horn: 1 ECU\n")
	if second2.Current.BaseVersionID == nil || *second2.Current.BaseVersionID != *p.VersionID {
		t.Errorf("proposal base = %+v, want v1 %s", second2.Current, *p.VersionID)
	}
	review(t, o, d, second2, first, "approved", "").expect(t, http.StatusCreated)
	merge(t, o, d, second2, editor, false).expect(t, http.StatusOK)

	review(t, o, d, third, first, "approved", "").expect(t, http.StatusCreated).decode(t, &third)
	if third.Checks.Mergeable || !third.Checks.Outdated || len(third.Checks.ApprovedBy) != 1 {
		t.Errorf("outdated proposal = %+v", third.Checks)
	}
	merge(t, o, d, third, editor, false).expect(t, http.StatusConflict)
	call(t, http.MethodPost, proposalPath(o, d, third)+"/revisions",
		map[string]any{"filename": "gr26.dbc", "content": []byte(statusDBC + "BO_ 512 Lights: 1 ECU\n")}, editor.Token).
		expect(t, http.StatusConflict)
	updated := statusDBC + "BO_ 512 Lights: 1 ECU\nBO_ 513 Horn: 1 ECU\n"
	call(t, http.MethodPost, proposalPath(o, d, third)+"/revisions", map[string]any{"filename": "gr26.dbc", "content": []byte(updated)}, editor.Token).
		expect(t, http.StatusCreated).decode(t, &third)
	if third.Current.Number != 2 || third.Checks.Outdated || len(third.Checks.ApprovedBy) != 0 || third.Checks.Mergeable {
		t.Errorf("updated proposal = %+v current %+v", third.Checks, third.Current)
	}
	review(t, o, d, third, second, "approved", "").expect(t, http.StatusCreated)
	merge(t, o, d, third, editor, false).expect(t, http.StatusOK)

	var detail canDatabase
	call(t, http.MethodGet, canDatabasesPath(o)+"/"+d.ID, nil, owner.Token).expect(t, http.StatusOK).decode(t, &detail)
	if detail.VersionCount != 3 || detail.OpenCount != 0 || detail.Latest.Note != "Add horn" {
		t.Errorf("database = %+v", detail)
	}

	rules := map[string]any{"required_approvals": 0, "dismiss_stale_approvals": true, "require_up_to_date": false}
	call(t, http.MethodPut, "/api/core/orgs/"+o.ID+"/can-review-rules", rules, editor.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPut, "/api/core/orgs/"+o.ID+"/can-review-rules", map[string]any{"required_approvals": 11, "dismiss_stale_approvals": true, "require_up_to_date": true}, owner.Token).
		expect(t, http.StatusBadRequest)
	var got canReviewRules
	call(t, http.MethodPut, "/api/core/orgs/"+o.ID+"/can-review-rules", rules, owner.Token).expect(t, http.StatusOK).decode(t, &got)
	if got.Source != "organization" || got.RequiredApprovals != 0 {
		t.Errorf("org rules = %+v", got)
	}
	call(t, http.MethodGet, "/api/core/orgs/"+o.ID+"/can-review-rules", nil, member.Token).expect(t, http.StatusOK)

	quick := propose(t, o, d, editor, "Quick fix", updated+"\n// quick\n")
	if !quick.Checks.Mergeable || quick.Rules.Source != "organization" {
		t.Errorf("proposal under no-review rules = %+v", quick.Checks)
	}

	strict := map[string]any{"required_approvals": 2, "dismiss_stale_approvals": false, "require_up_to_date": true}
	call(t, http.MethodPut, canDatabasesPath(o)+"/"+d.ID+"/review-rules", strict, owner.Token).expect(t, http.StatusOK).decode(t, &got)
	if got.Source != "database" || got.RequiredApprovals != 2 {
		t.Errorf("database rules = %+v", got)
	}
	call(t, http.MethodGet, proposalPath(o, d, quick), nil, member.Token).expect(t, http.StatusOK).decode(t, &quick)
	if quick.Checks.Mergeable || quick.Checks.RequiredApprovals != 2 {
		t.Errorf("proposal under database rules = %+v", quick.Checks)
	}
	merge(t, o, d, quick, owner, true).expect(t, http.StatusOK)
	call(t, http.MethodDelete, canDatabasesPath(o)+"/"+d.ID+"/review-rules", nil, owner.Token).expect(t, http.StatusOK).decode(t, &got)
	if got.Source != "organization" || got.RequiredApprovals != 0 {
		t.Errorf("cleared database rules = %+v", got)
	}

	closing := propose(t, o, d, editor, "Maybe later", updated+"\n// later\n")
	call(t, http.MethodPost, proposalPath(o, d, closing)+"/close", nil, member.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, proposalPath(o, d, closing)+"/close", nil, editor.Token).expect(t, http.StatusOK).decode(t, &closing)
	if closing.Status != "closed" {
		t.Errorf("closed = %+v", closing)
	}
	merge(t, o, d, closing, editor, false).expect(t, http.StatusConflict)
	call(t, http.MethodPost, proposalPath(o, d, closing)+"/reopen", nil, editor.Token).expect(t, http.StatusOK).decode(t, &closing)
	if closing.Status != "open" {
		t.Errorf("reopened = %+v", closing)
	}

	var open []canProposal
	call(t, http.MethodGet, proposalsPath(o, d), nil, member.Token).expect(t, http.StatusOK).decode(t, &open)
	if len(open) != 1 || open[0].Number != closing.Number {
		t.Errorf("open proposals = %+v", open)
	}
	var all []canProposal
	call(t, http.MethodGet, proposalsPath(o, d)+"?status=all", nil, member.Token).expect(t, http.StatusOK).decode(t, &all)
	if len(all) != 5 || all[0].Number != 5 {
		t.Errorf("all proposals = %d", len(all))
	}
	call(t, http.MethodGet, proposalsPath(o, d), nil, newUser(t).Token).expect(t, http.StatusNotFound)
}
