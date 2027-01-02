// Package dbc parses CAN databases in the DBC format, following Vector's DBC
// File Format Documentation 1.0.5 and tolerating what CANdb++, cantools and
// canmatrix write in practice.
package dbc

import "fmt"

type ByteOrder string

const (
	LittleEndian ByteOrder = "little_endian"
	BigEndian    ByteOrder = "big_endian"
)

type ValueType string

const (
	Integer ValueType = "integer"
	// Float is IEEE 754 single precision, or half precision in 16 bits as
	// cantools reads it.
	Float  ValueType = "float"
	Double ValueType = "double"
)

// IndependentMessageName holds signals that belong to no message.
const IndependentMessageName = "VECTOR__INDEPENDENT_SIG_MSG"

// NoNode stands in for a missing transmitter or receiver.
const NoNode = "Vector__XXX"

const (
	MaxStandardID = 0x7FF
	MaxExtendedID = 0x1FFFFFFF
	MaxMessageLen = 64
	// MaxISOTPLen is the longest payload ISO-TP can split over CAN frames.
	MaxISOTPLen  = 4095
	MaxSignalLen = 64
	extendedFlag = 0x80000000
)

type Database struct {
	Version             string              `json:"version"`
	NewSymbols          []string            `json:"new_symbols"`
	BitTiming           *BitTiming          `json:"bit_timing"`
	Comment             string              `json:"comment"`
	Nodes               []Node              `json:"nodes"`
	ValueTables         []ValueTable        `json:"value_tables"`
	Messages            []Message           `json:"messages"`
	EnvironmentVars     []EnvironmentVar    `json:"environment_variables"`
	AttributeDefs       []AttributeDef      `json:"attribute_definitions"`
	Attributes          []Attribute         `json:"attributes"`
	RelationAttributes  []RelationAttribute `json:"relation_attributes"`
	Warnings            []Diagnostic        `json:"warnings"`
	independentMessages []Message
}

type BitTiming struct {
	Baudrate uint64 `json:"baudrate"`
	BTR1     uint64 `json:"btr1"`
	BTR2     uint64 `json:"btr2"`
}

type Node struct {
	Name       string      `json:"name"`
	Comment    string      `json:"comment"`
	Attributes []Attribute `json:"attributes"`
}

type ValueTable struct {
	Name   string             `json:"name"`
	Values []ValueDescription `json:"values"`
}

type ValueDescription struct {
	Value       int64  `json:"value"`
	Description string `json:"description"`
}

type Message struct {
	ID           uint32        `json:"id"`
	Extended     bool          `json:"extended"`
	Name         string        `json:"name"`
	Size         int           `json:"size"`
	Transmitter  string        `json:"transmitter"`
	Transmitters []string      `json:"transmitters"`
	Comment      string        `json:"comment"`
	Signals      []Signal      `json:"signals"`
	SignalGroups []SignalGroup `json:"signal_groups"`
	Attributes   []Attribute   `json:"attributes"`
	// Derived from the GenMsgCycleTime and VFrameFormat attributes.
	CycleTime *int64 `json:"cycle_time_ms"`
	FD        bool   `json:"fd"`
	// ISOTP marks a message laid out as a reassembled ISO-TP payload rather
	// than one CAN frame, from the TransportProtocolType attribute.
	ISOTP bool `json:"isotp"`
	line  int
}

// RawID is the identifier as a DBC file writes it, with bit 31 marking an
// extended frame.
func (m Message) RawID() uint32 {
	if m.Extended {
		return m.ID | extendedFlag
	}
	return m.ID
}

func (m Message) IDString() string {
	if m.Extended {
		return fmt.Sprintf("0x%08X", m.ID)
	}
	return fmt.Sprintf("0x%03X", m.ID)
}

type Signal struct {
	Name              string             `json:"name"`
	StartBit          int                `json:"start_bit"`
	Size              int                `json:"size"`
	ByteOrder         ByteOrder          `json:"byte_order"`
	Signed            bool               `json:"signed"`
	ValueType         ValueType          `json:"value_type"`
	Factor            float64            `json:"factor"`
	Offset            float64            `json:"offset"`
	Min               float64            `json:"min"`
	Max               float64            `json:"max"`
	Unit              string             `json:"unit"`
	Receivers         []string           `json:"receivers"`
	Multiplexer       bool               `json:"multiplexer"`
	MultiplexValue    *uint64            `json:"multiplex_value"`
	MultiplexRanges   []MultiplexRange   `json:"multiplex_ranges"`
	Comment           string             `json:"comment"`
	ValueDescriptions []ValueDescription `json:"value_descriptions"`
	Attributes        []Attribute        `json:"attributes"`
	// Derived from the GenSigStartValue attribute, as a raw value.
	StartValue *float64 `json:"start_value"`
	// Decodable is false for a signal its message cannot hold, such as one
	// running past the end of the payload. The rest of the file still works.
	Decodable bool `json:"decodable"`
	// MapacheSignal is the signal this one is stored as, from SignalName.
	MapacheSignal string `json:"mapache_signal"`
	line          int
}

// MultiplexRange comes from SG_MUL_VAL_: the signal is present while Switch
// holds a value in [Low, High].
type MultiplexRange struct {
	Switch string `json:"switch"`
	Low    uint64 `json:"low"`
	High   uint64 `json:"high"`
}

type SignalGroup struct {
	Name        string   `json:"name"`
	Repetitions uint64   `json:"repetitions"`
	Signals     []string `json:"signals"`
}

type EnvironmentVar struct {
	Name              string             `json:"name"`
	Type              string             `json:"type"`
	Min               float64            `json:"min"`
	Max               float64            `json:"max"`
	Unit              string             `json:"unit"`
	Initial           float64            `json:"initial"`
	ID                uint64             `json:"id"`
	Access            string             `json:"access"`
	Nodes             []string           `json:"nodes"`
	DataSize          *uint64            `json:"data_size"`
	Comment           string             `json:"comment"`
	ValueDescriptions []ValueDescription `json:"value_descriptions"`
	Attributes        []Attribute        `json:"attributes"`
}

type ObjectType string

const (
	ObjectNetwork        ObjectType = ""
	ObjectNode           ObjectType = "BU_"
	ObjectMessage        ObjectType = "BO_"
	ObjectSignal         ObjectType = "SG_"
	ObjectEnvironmentVar ObjectType = "EV_"
	ObjectNodeSignal     ObjectType = "BU_SG_REL_"
	ObjectNodeMessage    ObjectType = "BU_BO_REL_"
	ObjectNodeEnvVar     ObjectType = "BU_EV_REL_"
)

type AttributeKind string

const (
	AttrInt    AttributeKind = "INT"
	AttrHex    AttributeKind = "HEX"
	AttrFloat  AttributeKind = "FLOAT"
	AttrString AttributeKind = "STRING"
	AttrEnum   AttributeKind = "ENUM"
)

type AttributeDef struct {
	Name    string        `json:"name"`
	Object  ObjectType    `json:"object"`
	Kind    AttributeKind `json:"kind"`
	Min     *float64      `json:"min"`
	Max     *float64      `json:"max"`
	Values  []string      `json:"values"`
	Default *string       `json:"default"`
}

// Attribute is an attribute value with enums resolved to their label, so
// Value is always what a person reads.
type Attribute struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type RelationAttribute struct {
	Name      string     `json:"name"`
	Object    ObjectType `json:"object"`
	Node      string     `json:"node"`
	MessageID *uint32    `json:"message_id"`
	Signal    string     `json:"signal"`
	EnvVar    string     `json:"environment_variable"`
	Value     string     `json:"value"`
}

type Diagnostic struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

type SyntaxError struct {
	Line, Column int
	Message      string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Message)
}

// ValidationError lists every problem that makes a database unusable for
// decoding, unlike warnings, which are kept on the database.
type ValidationError struct {
	Problems []Diagnostic
}

func (e *ValidationError) Error() string {
	if len(e.Problems) == 1 {
		return fmt.Sprintf("line %d: %s", e.Problems[0].Line, e.Problems[0].Message)
	}
	return fmt.Sprintf("%d problems, first at line %d: %s", len(e.Problems), e.Problems[0].Line, e.Problems[0].Message)
}
