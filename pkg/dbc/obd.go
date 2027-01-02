package dbc

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// SignalCycleAttribute is the signal attribute, in milliseconds, that sets
// how often the request answering with it is sent.
const SignalCycleAttribute = "GenSigCycleTime"

const (
	slowPeriodMs = 2000
	answerOffset = 0x40
)

// OBDRequest is a diagnostic read whose answer a database can decode. Asking
// it on TxID makes the car answer on MessageID.
type OBDRequest struct {
	MessageID uint32 `json:"message_id"`
	Extended  bool   `json:"extended"`
	TxID      uint32 `json:"tx_id"`
	// TxAddress and RxAddress start every frame of an ECU that uses ISO-TP
	// extended addressing, and are nil for the rest.
	TxAddress *uint8 `json:"tx_address"`
	RxAddress *uint8 `json:"rx_address"`
	// Data is the request in hex, service first, such as 010C.
	Data string `json:"data"`
	// PeriodMs is the pause between two requests, 0 to ask as often as possible.
	PeriodMs int `json:"period_ms"`
	// LengthPrefixed means the signals' bits count from the length byte ahead
	// of the answer rather than from the answer itself.
	LengthPrefixed bool        `json:"length_prefixed"`
	Signals        []OBDSignal `json:"signals"`
}

type OBDSignal struct {
	Name      string    `json:"name"`
	Label     string    `json:"label"`
	Unit      string    `json:"unit"`
	StartBit  int       `json:"start_bit"`
	Size      int       `json:"size"`
	ByteOrder ByteOrder `json:"byte_order"`
	Signed    bool      `json:"signed"`
	ValueType ValueType `json:"value_type"`
	Factor    float64   `json:"factor"`
	Offset    float64   `json:"offset"`
}

// idBytes is how many bytes name what is read, for each service that only
// reads current values by identifier.
var idBytes = map[byte]int{0x01: 1, 0x1A: 1, 0x21: 1, 0x22: 2}

// Standard PIDs that hardly move but whose unit does not say so: long term
// fuel trims, fuel level, barometric pressure and battery voltage.
var slowPIDs = []string{"0107", "0109", "012F", "0133", "0142"}

var slowUnits = []string{"", "degc", "°c", "c", "degf", "°f", "km", "mi", "miles", "s", "sec", "seconds", "min", "minutes", "h", "hours", "days"}

// OBDRequests works out which diagnostic reads a database describes the
// answers to, from the service and identifier its multiplexers select.
func (db *Database) OBDRequests() []OBDRequest {
	out := []OBDRequest{}
	for _, m := range db.Messages {
		target, ok := requestTarget(m)
		if !ok {
			continue
		}
		dm := newDecoderMessage(m)
		index := map[string]int{}
		explicit := map[string]bool{}
		for i, s := range m.Signals {
			if s.Multiplexer || !dm.signals[i].stored {
				continue
			}
			data, ok := dm.requestFor(i, dm.answerAt())
			if !ok {
				continue
			}
			j, seen := index[data]
			if !seen {
				j = len(out)
				index[data] = j
				r := target
				r.LengthPrefixed = dm.prefixed
				r.Data = data
				r.PeriodMs = -1
				out = append(out, r)
			}
			r := &out[j]
			r.Signals = append(r.Signals, OBDSignal{
				Name: s.MapacheSignal, Label: s.Name, Unit: s.Unit, StartBit: s.StartBit, Size: s.Size,
				ByteOrder: s.ByteOrder, Signed: s.Signed, ValueType: s.ValueType, Factor: s.Factor, Offset: s.Offset,
			})
			p, set := signalPeriod(s, data)
			if r.PeriodMs < 0 || (set && !explicit[data]) || (set == explicit[data] && p < r.PeriodMs) {
				r.PeriodMs = p
			}
			explicit[data] = explicit[data] || set
		}
	}
	return out
}

// signalPeriod is how often to ask for a signal, and whether the file says so
// rather than its unit.
func signalPeriod(s Signal, data string) (ms int, set bool) {
	if v, ok := attributeValue(s.Attributes, SignalCycleAttribute); ok {
		if ms, err := strconv.ParseFloat(v, 64); err == nil && ms >= 0 && ms <= 600_000 {
			return int(ms), true
		}
	}
	if slices.Contains(slowPIDs, data) || slices.Contains(slowUnits, strings.ToLower(strings.TrimSpace(s.Unit))) {
		return slowPeriodMs, false
	}
	return 0, false
}

// lengthPrefixed looks for where the multiplexers put the answer's service,
// because files marked ISOTP use both layouts.
func (m *decoderMessage) lengthPrefixed() bool {
	for at, prefixed := range []bool{false, true} {
		for i, s := range m.signals {
			if s.isSwitch {
				continue
			}
			if _, ok := m.requestFor(i, at); ok {
				return prefixed
			}
		}
	}
	return !m.isotp
}

func (m *decoderMessage) answerAt() int {
	if m.prefixed {
		return 1
	}
	return 0
}

// requestFor reads signal i's service and identifier out of the multiplexer
// values that must hold for it to be present, with the service in byte at.
func (m *decoderMessage) requestFor(i, at int) (string, bool) {
	known := map[int]byte{}
	value := map[int]byte{}
	visited := map[int]bool{}
	var collect func(i int) bool
	collect = func(i int) bool {
		if visited[i] {
			return false
		}
		visited[i] = true
		for _, c := range m.signals[i].conds {
			if len(c.ranges) != 1 || c.ranges[0][0] != c.ranges[0][1] {
				return false
			}
			for bit, pos := range m.signals[c.sw].bits {
				known[pos/8] |= 1 << (pos % 8)
				if bit < 64 && c.ranges[0][0]>>bit&1 == 1 {
					value[pos/8] |= 1 << (pos % 8)
				}
			}
			if !collect(c.sw) {
				return false
			}
		}
		return true
	}
	if !collect(i) {
		return "", false
	}

	var service byte
	switch known[at] {
	case 0xFF:
		service = value[at]
	case 0x0F:
		service = value[at] | answerOffset
	default:
		return "", false
	}
	if service < answerOffset {
		return "", false
	}
	service -= answerOffset
	n, ok := idBytes[service]
	if !ok {
		return "", false
	}
	data := fmt.Sprintf("%02X", service)
	for b := at + 1; b <= at+n; b++ {
		if known[b] != 0xFF {
			return "", false
		}
		data += fmt.Sprintf("%02X", value[b])
	}
	// Every 32nd standard PID lists the PIDs after it that the car supports.
	if service == 0x01 && value[at+1]%0x20 == 0 {
		return "", false
	}
	return data, true
}

var commentedRequestID = regexp.MustCompile(`(?i)\brequest ID (?:0x)?([0-9A-F]{8}|[0-9A-F]{3})\b`)

// warnUnaskable points out diagnostic answers that nothing says how to ask for.
func warnUnaskable(db *Database) {
	for _, m := range db.Messages {
		if _, ok := requestTarget(m); ok || !m.ISOTP {
			continue
		}
		dm := newDecoderMessage(m)
		for i, s := range dm.signals {
			if _, ok := dm.requestFor(i, dm.answerAt()); ok && !s.isSwitch {
				db.Warnings = append(db.Warnings, Diagnostic{
					Line:    m.line,
					Message: fmt.Sprintf("message %s holds diagnostic answers but not where to ask for them; set its IsoTpTxId attribute to the request ID", m.Name),
				})
				break
			}
		}
	}
}

// requestTarget is where to ask for a message's answers: what its IsoTp
// attributes or comment say, or else the ID the standards pair it with.
func requestTarget(m Message) (OBDRequest, bool) {
	r := OBDRequest{MessageID: m.ID, Extended: m.Extended, Signals: []OBDSignal{}}
	limit := uint64(MaxStandardID)
	if m.Extended {
		limit = MaxExtendedID
	}
	if v, ok := attributeValue(m.Attributes, "IsoTpTxId"); ok {
		if id, err := strconv.ParseUint(v, 10, 32); err == nil && id <= limit {
			r.TxID = uint32(id)
		}
	}
	if match := commentedRequestID.FindStringSubmatch(m.Comment); r.TxID == 0 && match != nil {
		if id, err := strconv.ParseUint(match[1], 16, 32); err == nil && id <= limit {
			r.TxID = uint32(id)
		}
	}
	if r.TxID == 0 {
		switch {
		case !m.Extended && m.ID >= 0x7E8 && m.ID <= 0x7EF:
			r.TxID = m.ID - 8
		case m.Extended && m.ID&0x1FFFFF00 == 0x18DAF100:
			r.TxID = 0x18DA00F1 | m.ID&0xFF<<8
		default:
			return OBDRequest{}, false
		}
	}
	if v, _ := attributeValue(m.Attributes, "IsoTpAddressing"); strings.EqualFold(v, "Extended") {
		tx, okTx := addressByte(m.Attributes, "IsoTpTxAddress")
		rx, okRx := addressByte(m.Attributes, "IsoTpRxAddress")
		if !okTx || !okRx {
			return OBDRequest{}, false
		}
		r.TxAddress, r.RxAddress = &tx, &rx
	}
	return r, true
}

func addressByte(attrs []Attribute, name string) (uint8, bool) {
	v, ok := attributeValue(attrs, name)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseUint(v, 10, 8)
	return uint8(n), err == nil
}
