package dbc

import (
	"errors"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

func parseFixture(t *testing.T) *Database {
	t.Helper()
	src, err := os.ReadFile("testdata/example.dbc")
	if err != nil {
		t.Fatal(err)
	}
	db, err := Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return db
}

func message(t *testing.T, db *Database, name string) Message {
	t.Helper()
	for _, m := range db.Messages {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("no message %s", name)
	return Message{}
}

func signal(t *testing.T, m Message, name string) Signal {
	t.Helper()
	for _, s := range m.Signals {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("message %s has no signal %s", m.Name, name)
	return Signal{}
}

func ptr[T any](v T) *T { return &v }

func TestParseHeader(t *testing.T) {
	db := parseFixture(t)
	if db.Version != "1.2" {
		t.Errorf("version = %q", db.Version)
	}
	if want := []string{"NS_DESC_", "CM_", "BA_DEF_", "BA_", "VAL_", "SIG_VALTYPE_", "SG_MUL_VAL_"}; !reflect.DeepEqual(db.NewSymbols, want) {
		t.Errorf("new symbols = %v", db.NewSymbols)
	}
	if want := (&BitTiming{Baudrate: 500, BTR1: 12, BTR2: 34}); !reflect.DeepEqual(db.BitTiming, want) {
		t.Errorf("bit timing = %+v", db.BitTiming)
	}
	var nodes []string
	for _, n := range db.Nodes {
		nodes = append(nodes, n.Name)
	}
	if want := []string{"ECU", "Dash", "Inverter"}; !reflect.DeepEqual(nodes, want) {
		t.Errorf("nodes = %v", nodes)
	}
	if db.Nodes[0].Comment != "Engine control" || !reflect.DeepEqual(db.Nodes[0].Attributes, []Attribute{{"NodeLayer", "3"}}) {
		t.Errorf("ECU = %+v", db.Nodes[0])
	}
	if db.Comment != `Network "under test"` {
		t.Errorf("network comment = %q", db.Comment)
	}
	if !reflect.DeepEqual(db.Attributes, []Attribute{{"BusType", "CAN FD"}}) {
		t.Errorf("network attributes = %+v", db.Attributes)
	}
	want := []ValueTable{{Name: "Gear", Values: []ValueDescription{{0, "Neutral"}, {1, "First"}, {-1, "Reverse"}}}}
	if !reflect.DeepEqual(db.ValueTables, want) {
		t.Errorf("value tables = %+v", db.ValueTables)
	}
	if len(db.Warnings) != 0 {
		t.Errorf("warnings = %+v", db.Warnings)
	}
}

func TestParseMessages(t *testing.T) {
	db := parseFixture(t)
	if len(db.Messages) != 2 {
		t.Fatalf("got %d messages, want 2 without the independent signal holder", len(db.Messages))
	}

	status := message(t, db, "Status")
	if status.ID != 256 || status.Extended || status.Size != 8 || status.Transmitter != "ECU" || status.FD {
		t.Errorf("Status = %+v", status)
	}
	if status.Comment != "Main status\nover two lines" {
		t.Errorf("Status comment = %q", status.Comment)
	}
	if status.CycleTime == nil || *status.CycleTime != 10 {
		t.Errorf("Status cycle time = %v", status.CycleTime)
	}
	if want := []SignalGroup{{Name: "Drive", Repetitions: 1, Signals: []string{"Speed", "Torque"}}}; !reflect.DeepEqual(status.SignalGroups, want) {
		t.Errorf("Status groups = %+v", status.SignalGroups)
	}

	battery := message(t, db, "Battery")
	if battery.ID != 0x18FEF1FE || !battery.Extended || battery.RawID() != 2566844926 || battery.IDString() != "0x18FEF1FE" {
		t.Errorf("Battery ID = %#x extended=%v", battery.ID, battery.Extended)
	}
	if !battery.FD || battery.Size != 64 {
		t.Errorf("Battery FD = %v size = %d", battery.FD, battery.Size)
	}
	if battery.CycleTime == nil || *battery.CycleTime != 100 {
		t.Errorf("Battery cycle time should fall back to the default, got %v", battery.CycleTime)
	}
	if !reflect.DeepEqual(battery.Transmitters, []string{"Inverter", "ECU"}) {
		t.Errorf("Battery transmitters = %v", battery.Transmitters)
	}
	if !reflect.DeepEqual(battery.Attributes, []Attribute{{"VFrameFormat", "ExtendedCAN_FD"}}) {
		t.Errorf("Battery attributes = %+v", battery.Attributes)
	}
}

func TestParseSignals(t *testing.T) {
	db := parseFixture(t)
	status := message(t, db, "Status")
	battery := message(t, db, "Battery")

	speed := signal(t, status, "Speed")
	want := Signal{
		Name: "Speed", StartBit: 0, Size: 16, ByteOrder: LittleEndian, ValueType: Integer,
		Factor: 0.01, Max: 655.35, Unit: "km/h", Receivers: []string{"Dash", "Inverter"},
		Comment: "Vehicle speed", Attributes: []Attribute{{"GenSigStartValue", "42"}}, StartValue: ptr(42.0),
		Decodable: true, MapacheSignal: "ecu.speed", line: speed.line,
	}
	if !reflect.DeepEqual(speed, want) {
		t.Errorf("Speed =\n%+v\nwant\n%+v", speed, want)
	}

	torque := signal(t, status, "Torque")
	if torque.ByteOrder != BigEndian || !torque.Signed || torque.Factor != 0.5 || torque.Offset != -10 || torque.Min != -1034 {
		t.Errorf("Torque = %+v", torque)
	}

	gear := signal(t, status, "Gear")
	if want := []ValueDescription{{0, "Neutral"}, {1, "First"}, {-1, "Reverse"}}; !reflect.DeepEqual(gear.ValueDescriptions, want) {
		t.Errorf("Gear values = %+v", gear.ValueDescriptions)
	}

	ratio := signal(t, status, "Ratio")
	if ratio.Factor != 0.001 || ratio.Max != 65.535 || !reflect.DeepEqual(ratio.Receivers, []string{"Vector__XXX"}) {
		t.Errorf("Ratio = %+v", ratio)
	}

	mode := signal(t, battery, "Mode")
	if !mode.Multiplexer || mode.MultiplexValue != nil {
		t.Errorf("Mode = %+v", mode)
	}
	voltage := signal(t, battery, "CellVoltage")
	if voltage.Multiplexer || voltage.MultiplexValue == nil || *voltage.MultiplexValue != 0 {
		t.Errorf("CellVoltage = %+v", voltage)
	}
	temp := signal(t, battery, "CellTemp")
	wantRanges := []MultiplexRange{{"Mode", 1, 1}, {"Mode", 3, 5}}
	if !reflect.DeepEqual(temp.MultiplexRanges, wantRanges) {
		t.Errorf("CellTemp ranges = %+v", temp.MultiplexRanges)
	}
	if current := signal(t, battery, "Current"); current.ValueType != Float {
		t.Errorf("Current value type = %s", current.ValueType)
	}
}

func TestParseEnvironmentAndAttributes(t *testing.T) {
	db := parseFixture(t)
	if len(db.EnvironmentVars) != 1 {
		t.Fatalf("environment variables = %+v", db.EnvironmentVars)
	}
	ev := db.EnvironmentVars[0]
	want := EnvironmentVar{
		Name: "Ignition", Type: "integer", Max: 1, ID: 1, Access: "read_string", Nodes: []string{"ECU", "Dash"},
		DataSize: ptr(uint64(4)), Comment: "Key position", ValueDescriptions: []ValueDescription{{0, "Off"}, {1, "On"}},
	}
	if !reflect.DeepEqual(ev, want) {
		t.Errorf("Ignition =\n%+v\nwant\n%+v", ev, want)
	}

	defs := map[string]AttributeDef{}
	for _, d := range db.AttributeDefs {
		defs[d.Name] = d
	}
	if d := defs["VFrameFormat"]; d.Object != ObjectMessage || d.Kind != AttrEnum || len(d.Values) != 16 || *d.Default != "StandardCAN" {
		t.Errorf("VFrameFormat = %+v", d)
	}
	if d := defs["BusType"]; d.Object != ObjectNetwork || d.Kind != AttrString || *d.Default != "CAN" {
		t.Errorf("BusType = %+v", d)
	}
	if d := defs["GenSigStartValue"]; *d.Min != -3.4e38 || *d.Max != 3.4e38 {
		t.Errorf("GenSigStartValue = %+v", d)
	}
	if d := defs["GenSigTimeout"]; d.Object != ObjectNodeSignal || *d.Default != "0" {
		t.Errorf("GenSigTimeout = %+v", d)
	}
	wantRel := []RelationAttribute{{Name: "GenSigTimeout", Object: ObjectNodeSignal, Node: "Dash", MessageID: ptr(uint32(256)), Signal: "Speed", Value: "250"}}
	if !reflect.DeepEqual(db.RelationAttributes, wantRel) {
		t.Errorf("relation attributes = %+v", db.RelationAttributes)
	}
}

func TestBits(t *testing.T) {
	tests := []struct {
		name string
		sig  Signal
		want []int
	}{
		{"little endian in one byte", Signal{StartBit: 3, Size: 4, ByteOrder: LittleEndian}, []int{3, 4, 5, 6}},
		{"little endian across bytes", Signal{StartBit: 6, Size: 4, ByteOrder: LittleEndian}, []int{6, 7, 8, 9}},
		{"big endian in one byte", Signal{StartBit: 7, Size: 8, ByteOrder: BigEndian}, []int{0, 1, 2, 3, 4, 5, 6, 7}},
		{"big endian 16 bits", Signal{StartBit: 7, Size: 16, ByteOrder: BigEndian}, []int{8, 9, 10, 11, 12, 13, 14, 15, 0, 1, 2, 3, 4, 5, 6, 7}},
		{"big endian from mid byte", Signal{StartBit: 2, Size: 6, ByteOrder: BigEndian}, []int{13, 14, 15, 0, 1, 2}},
		{"big endian 12 bits", Signal{StartBit: 23, Size: 12, ByteOrder: BigEndian}, []int{28, 29, 30, 31, 16, 17, 18, 19, 20, 21, 22, 23}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.sig.Bits(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Bits() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSyntaxErrors(t *testing.T) {
	tests := []struct {
		name       string
		src        string
		line, col  int
		messageHas string
	}{
		{"unterminated string", "VERSION \"1.0\n", 1, 9, "unterminated string"},
		{"bad character", "BU_: A\nBO_ 1 M: 8 A $\n", 2, 14, "unexpected character"},
		{"bad byte order", "BU_: A\nBO_ 1 M: 8 A\n SG_ S : 0|8@2+ (1,0) [0|0] \"\" A\n", 3, 14, "byte order"},
		{"missing colon", "BU_: A\nBO_ 1 M 8 A\n", 2, 9, `expected ":"`},
		{"signal outside message", "BU_: A\n SG_ S : 0|8@1+ (1,0) [0|0] \"\" A\n", 2, 2, "signal outside a message"},
		{"unterminated value description", "VAL_ 1 S 0 \"a\" BO_\n", 1, 16, "expected value"},
		{"bad multiplexer", "BU_: A\nBO_ 1 M: 8 A\n SG_ S x : 0|8@1+ (1,0) [0|0] \"\" A\n", 3, 8, "multiplexer"},
		{"extended ID beyond 29 bits", "BU_: A\nBO_ 4294967295 M: 8 A\n", 2, 1, "beyond 29 bits"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.src))
			var syntax *SyntaxError
			if !errors.As(err, &syntax) {
				t.Fatalf("err = %v, want a syntax error", err)
			}
			if syntax.Line != tt.line || syntax.Column != tt.col || !strings.Contains(syntax.Message, tt.messageHas) {
				t.Errorf("got %d:%d %q, want %d:%d containing %q", syntax.Line, syntax.Column, syntax.Message, tt.line, tt.col, tt.messageHas)
			}
		})
	}
}

const header = "BU_: A B\n"

func TestValidationErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"duplicate ID", "BO_ 1 M: 8 A\nBO_ 1 N: 8 A\n", "share ID 0x001"},
		{"duplicate name", "BO_ 1 M: 8 A\nBO_ 2 M: 8 A\n", "more than one message is named M"},
		{"duplicate signal", "BO_ 1 M: 8 A\n SG_ S : 0|8@1+ (1,0) [0|0] \"\" B\n SG_ S : 8|8@1+ (1,0) [0|0] \"\" B\n", "more than one signal named S"},
		{"oversized message", "BO_ 1 M: 65 A\n", "at most 64"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(header + tt.src))
			var invalid *ValidationError
			if !errors.As(err, &invalid) {
				t.Fatalf("err = %v, want a validation error", err)
			}
			if !strings.Contains(invalid.Problems[0].Message, tt.want) {
				t.Errorf("problem = %q, want it to contain %q", invalid.Problems[0].Message, tt.want)
			}
		})
	}
}

func TestUndecodableSignals(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"signal past the end", "BO_ 1 M: 1 A\n SG_ S : 4|8@1+ (1,0) [0|0] \"\" B\n", "does not fit in 1-byte message M"},
		{"big endian past the end", "BO_ 1 M: 1 A\n SG_ S : 3|8@0+ (1,0) [0|0] \"\" B\n", "does not fit"},
		{"zero length signal", "BO_ 1 M: 8 A\n SG_ S : 0|0@1+ (1,0) [0|0] \"\" B\n", "signals are 1 to 64 bits"},
		{"float length", "BO_ 1 M: 8 A\n SG_ S : 0|8@1+ (1,0) [0|0] \"\" B\nSIG_VALTYPE_ 1 S : 1;\n", "floats are 16 or 32 bits"},
		{"double length", "BO_ 1 M: 8 A\n SG_ S : 0|32@1+ (1,0) [0|0] \"\" B\nSIG_VALTYPE_ 1 S 2;\n", "doubles are 64 bits"},
		{"multiplexed without switch", "BO_ 1 M: 8 A\n SG_ S m1 : 0|8@1+ (1,0) [0|0] \"\" B\n", "no multiplexer switch"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first := strings.Index(tt.src, "\n") + 1
			src := header + tt.src[:first] + " SG_ Fine : 0|1@1+ (1,0) [0|0] \"\" B\n" + tt.src[first:]
			db, err := Parse([]byte(src))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			signals := db.Messages[0].Signals
			if len(signals) != 2 || !signals[0].Decodable || signals[1].Decodable {
				t.Errorf("signals = %+v, want Fine decodable and S not", signals)
			}
			for _, w := range db.Warnings {
				if strings.Contains(w.Message, tt.want) && strings.Contains(w.Message, "will not be decoded") {
					return
				}
			}
			t.Errorf("warnings = %+v, want one containing %q", db.Warnings, tt.want)
		})
	}
}

func TestWarnings(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"overlap", "BO_ 1 M: 8 A\n SG_ S : 0|8@1+ (1,0) [0|0] \"\" B\n SG_ T : 4|8@1+ (1,0) [0|0] \"\" B\n", "T overlaps S"},
		{"multiplexed branches do not overlap each other", "BO_ 1 M: 8 A\n SG_ X M : 0|8@1+ (1,0) [0|0] \"\" B\n SG_ S m0 : 8|8@1+ (1,0) [0|0] \"\" B\n SG_ T m1 : 8|8@1+ (1,0) [0|0] \"\" B\n SG_ U m1 : 12|8@1+ (1,0) [0|0] \"\" B\n", "U overlaps T"},
		{"unknown node", "BO_ 1 M: 8 C\n", "transmitter C of M is not a listed node"},
		{"standard ID beyond 11 bits", "BO_ 4096 M: 8 A\n", "beyond 11 bits"},
		{"classic frame longer than 8 bytes", "BO_ 1 M: 12 A\n", "not marked as CAN FD"},
		{"unknown message reference", "CM_ BO_ 7 \"x\";\n", "no message has ID 7"},
		{"unknown signal reference", "BO_ 1 M: 8 A\nVAL_ 1 Z 0 \"x\";\n", "message M has no signal Z"},
		{"unsupported statement", "BO_ 1 M: 8 A\nCAT_DEF_ 1 X 0;\n", "ignored CAT_DEF_"},
		{"zero factor", "BO_ 1 M: 8 A\n SG_ S : 0|8@1+ (0,5) [0|0] \"\" B\n", "factor of 0"},
		{"undefined attribute", "BA_ \"Foo\" 1;\n", "Foo has no definition"},
		{"missing semicolon before the next statement", "BO_ 1 M: 8 A\n SG_ S : 0|8@1+ (1,0) [0|0] \"\" B\nVAL_ 1 S 0 \"a\"\nCM_ \"x\"", `missing ";"`},
		{"signal comment without a signal", "BO_ 1 M: 8 A\nCM_ SG_ 1 \"x\";\n", "names no signal"},
		{"comment without an object type", "BO_ 1 M: 8 A\nCM_ 1 \"x\";\n", "does not say it is for BO_"},
		{"multiplexer indicator without a value", "BO_ 1 M: 8 A\n SG_ S m : 0|8@1+ (1,0) [0|0] \"\" B\n SG_ T m1 : 8|8@1+ (1,0) [0|0] \"\" B\n", "read it as the multiplexer switch"},
		{"enum index out of range", "BA_DEF_ \"E\" ENUM \"a\",\"b\";\nBA_ \"E\" 5;\n", "no enum value 5"},
		{"two messages write one signal", "BO_ 1 M: 8 A\n SG_ Timestamp : 0|8@1+ (1,0) [0|0] \"\" B\nBO_ 2 N: 8 A\n SG_ Timestamp : 0|8@1+ (1,0) [0|0] \"\" B\n", "a.timestamp would be written by 2 messages: M, N"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, err := Parse([]byte(header + tt.src))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			for _, w := range db.Warnings {
				if strings.Contains(w.Message, tt.want) {
					return
				}
			}
			t.Errorf("warnings = %+v, want one containing %q", db.Warnings, tt.want)
		})
	}
}

func TestTolerance(t *testing.T) {
	src := strings.Join([]string{
		"// exported by a tool",
		"VERSION \"\"",
		"NS_ :",
		"BS_:",
		"BU_:",
		"BO_ 1 M: 8 Vector__XXX",
		" SG_ S : 0|8@1+ (1e-1,+0) [-1.5E+2|1.5e2] \"\xb0C\" VECTOR__xxx",
		"BA_DEF_ BO_ \"Text\" STRING ;",
		"BA_ \"Text\" BO_ 1 Unquoted;",
		"SIG_VALTYPE_ 1 S 0;",
		"BO_ 2017 2017_5: 8 Vector__XXX",
		" SG_ 64_BIT_LE : 0|64@1+ (1,0) [0|0] \"\" Vector__XXX",
		"BO_ 1073741824 VECTOR__INDEPENDENT_SIG_MSG: 0 Vector__XXX",
		" SG_ Orphan : 0|8@1+ (1,0) [0|0] \"\" Vector__XXX",
	}, "\r\n") + "\r\n"
	db, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(db.Messages) != 2 || db.Messages[1].Name != "2017_5" || db.Messages[1].Signals[0].Name != "64_BIT_LE" {
		t.Fatalf("messages = %+v", db.Messages)
	}
	s := db.Messages[0].Signals[0]
	if s.Factor != 0.1 || s.Min != -150 || s.Max != 150 || s.Unit != "°C" {
		t.Errorf("S = %+v", s)
	}
	if got := db.Messages[0].Attributes; !reflect.DeepEqual(got, []Attribute{{"Text", "Unquoted"}}) {
		t.Errorf("attributes = %+v", got)
	}
	if len(db.Warnings) != 0 {
		t.Errorf("warnings = %+v", db.Warnings)
	}
}

func TestDecodeText(t *testing.T) {
	if got := decodeText([]byte("\xef\xbb\xbfA\x80\xb0")); got != "A€°" {
		t.Errorf("decodeText = %q", got)
	}
	if got := decodeText([]byte("Ünïcode")); got != "Ünïcode" {
		t.Errorf("UTF-8 should pass through, got %q", got)
	}
}

func TestSignalNames(t *testing.T) {
	db, err := Parse([]byte(header + "BO_ 1 Pedals: 8 ECU\n SG_ APPS_1 : 0|8@1+ (1,0) [0|0] \"\" B\n" +
		"BO_ 2 Lonely: 8 Vector__XXX\n SG_ Temp : 0|8@1+ (1,0) [0|0] \"\" B\n" +
		"BO_ 3 Muxed: 8 ECU\n SG_ Mode M : 0|8@1+ (1,0) [0|0] \"\" B\n SG_ A m0 : 8|8@1+ (1,0) [0|0] \"\" B\n SG_ B m1 : 8|8@1+ (1,0) [0|0] \"\" B\n" +
		"BO_ 4 LV_Status: 8 ECU\n SG_ Volts : 0|8@1+ (1,0) [0|0] \"\" B\n" +
		"BO_ 5 HV_Status: 8 ECU\n SG_ Volts : 0|8@1+ (1,0) [0|0] \"\" B\n" +
		"BO_ 6 Bad: 8 ECU\n SG_ Name : 0|8@1+ (1,0) [0|0] \"\" B\n" +
		"BA_DEF_ SG_ \"MapacheSignal\" STRING;\n" +
		"BA_ \"MapacheSignal\" SG_ 4 Volts \"ecu.lv.volts\";\n" +
		"BA_ \"MapacheSignal\" SG_ 5 Volts \"ecu.hv.volts\";\n" +
		"BA_ \"MapacheSignal\" SG_ 6 Name \"Not Valid\";\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, tt := range []struct{ message, signal, want string }{
		{"Pedals", "APPS_1", "ecu.apps_1"},
		{"Lonely", "Temp", "lonely.temp"},
		{"Muxed", "Mode", "ecu.mode"},
		{"Muxed", "B", "ecu.b"},
		{"LV_Status", "Volts", "ecu.lv.volts"},
		{"HV_Status", "Volts", "ecu.hv.volts"},
		{"Bad", "Name", "ecu.name"},
	} {
		if got := signal(t, message(t, db, tt.message), tt.signal).MapacheSignal; got != tt.want {
			t.Errorf("%s.%s = %q, want %q", tt.message, tt.signal, got, tt.want)
		}
	}
	unusable := false
	for _, w := range db.Warnings {
		if strings.Contains(w.Message, "would be written") {
			t.Errorf("unexpected conflict: %s", w.Message)
		}
		unusable = unusable || strings.Contains(w.Message, `MapacheSignal "Not Valid" of Name in Bad is not usable`)
	}
	if !unusable {
		t.Errorf("warnings = %+v, want one about the unusable MapacheSignal", db.Warnings)
	}
}

func TestDecode(t *testing.T) {
	db, err := Parse([]byte(header +
		"BO_ 256 Intel: 8 ECU\n SG_ U16 : 0|16@1+ (0.1,0) [0|0] \"\" B\n SG_ S8 : 16|8@1- (1,0) [0|0] \"\" B\n SG_ F32 : 32|32@1- (1,0) [0|0] \"\" B\n" +
		"BO_ 257 Moto: 2 ECU\n SG_ M12 : 7|12@0+ (1,0) [0|0] \"\" B\n" +
		"BO_ 258 Mux: 3 ECU\n SG_ Mode M : 0|8@1+ (1,0) [0|0] \"\" B\n SG_ A m1 : 8|8@1+ (1,0) [0|0] \"\" B\n SG_ B m2 : 8|16@1+ (1,5) [0|0] \"\" B\n" +
		"BO_ 2147483905 Ext: 1 ECU\n SG_ X : 0|8@1+ (2,0) [0|0] \"\" B\n" +
		"SIG_VALTYPE_ 256 F32 : 1;\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	d := NewDecoder(db)
	f32 := math.Float32bits(1.5)
	tests := []struct {
		name     string
		id       uint32
		extended bool
		data     []byte
		want     []Value
		matched  bool
	}{
		{"intel, signed and float", 256, false, []byte{0x10, 0x27, 0xFE, 0, byte(f32), byte(f32 >> 8), byte(f32 >> 16), byte(f32 >> 24)},
			[]Value{{"ecu.u16", 1000}, {"ecu.s8", -2}, {"ecu.f32", 1.5}}, true},
		{"short payload skips what does not fit", 256, false, []byte{0x10, 0x27}, []Value{{"ecu.u16", 1000}}, true},
		{"motorola", 257, false, []byte{0xAB, 0xC0}, []Value{{"ecu.m12", 0xABC}}, true},
		{"multiplexed layout 1", 258, false, []byte{1, 7, 0}, []Value{{"ecu.mode", 1}, {"ecu.a", 7}}, true},
		{"multiplexed layout 2", 258, false, []byte{2, 1, 1}, []Value{{"ecu.mode", 2}, {"ecu.b", 257 + 5}}, true},
		{"extended id", 257, true, []byte{3}, []Value{{"ecu.x", 6}}, true},
		{"standard id does not match an extended one", 257 | 0, false, []byte{3, 0}, []Value{{"ecu.m12", 0x030}}, true},
		{"unknown id", 999, false, []byte{1}, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, matched := d.Decode(tt.id, tt.extended, tt.data, nil)
			if matched != tt.matched || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Decode = %v, %v; want %v, %v", got, matched, tt.want, tt.matched)
			}
		})
	}
}
