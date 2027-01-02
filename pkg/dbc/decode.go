package dbc

import (
	"math"

	signals "github.com/gaucho-racing/mapache/pkg/signal"
)

// Value is one decoded reading, named as the Mapache signal it is stored as.
type Value struct {
	Name  string
	Value float64
}

// Decoder turns CAN frames into readings with one database. It is built once
// per version and is safe for concurrent use.
type Decoder struct {
	messages map[frameKey]*decoderMessage
}

type frameKey struct {
	id       uint32
	extended bool
}

type decoderMessage struct {
	isotp bool
	// prefixed means signals count their bits from the length byte ahead of a
	// diagnostic answer, as in a single CAN frame, rather than from the answer.
	prefixed bool
	signals  []decoderSignal
}

type decoderSignal struct {
	name      string
	bits      []int
	signed    bool
	valueType ValueType
	factor    float64
	offset    float64
	stored    bool
	isSwitch  bool
	conds     []muxCondition
}

// muxCondition holds while the switch at index sw is present and reads a
// value in one of its ranges.
type muxCondition struct {
	sw     int
	ranges [][2]uint64
}

func NewDecoder(db *Database) *Decoder {
	d := &Decoder{messages: make(map[frameKey]*decoderMessage, len(db.Messages))}
	for _, m := range db.Messages {
		d.messages[frameKey{m.ID, m.Extended}] = newDecoderMessage(m)
	}
	return d
}

func newDecoderMessage(m Message) *decoderMessage {
	index := make(map[string]int, len(m.Signals))
	root := -1
	for i, s := range m.Signals {
		index[s.Name] = i
		if s.Multiplexer && root < 0 && s.MultiplexValue == nil && len(s.MultiplexRanges) == 0 {
			root = i
		}
	}
	if root < 0 {
		for i, s := range m.Signals {
			if s.Multiplexer {
				root = i
				break
			}
		}
	}

	dm := &decoderMessage{isotp: m.ISOTP, signals: make([]decoderSignal, len(m.Signals))}
	for i, s := range m.Signals {
		ds := decoderSignal{
			name:      s.MapacheSignal,
			bits:      s.Bits(),
			signed:    s.Signed,
			valueType: s.ValueType,
			factor:    s.Factor,
			offset:    s.Offset,
			stored:    s.Decodable && signals.ValidateName(s.MapacheSignal) == nil,
			isSwitch:  s.Multiplexer,
		}
		switch {
		case len(s.MultiplexRanges) > 0:
			bySwitch := map[int]*muxCondition{}
			for _, r := range s.MultiplexRanges {
				sw, ok := index[r.Switch]
				if !ok {
					ds.stored = false
					continue
				}
				if bySwitch[sw] == nil {
					bySwitch[sw] = &muxCondition{sw: sw}
					ds.conds = append(ds.conds, muxCondition{sw: sw})
				}
				bySwitch[sw].ranges = append(bySwitch[sw].ranges, [2]uint64{r.Low, r.High})
			}
			for j := range ds.conds {
				ds.conds[j].ranges = bySwitch[ds.conds[j].sw].ranges
			}
		case s.MultiplexValue != nil && root >= 0 && root != i:
			ds.conds = []muxCondition{{sw: root, ranges: [][2]uint64{{*s.MultiplexValue, *s.MultiplexValue}}}}
		case s.MultiplexValue != nil:
			ds.stored = false
		}
		dm.signals[i] = ds
	}
	dm.prefixed = dm.lengthPrefixed()
	return dm
}

// Decode appends the readings one frame holds to out. Signals that run past
// a short payload, or whose multiplexer selects another layout, are skipped.
// matched is false when the database has no message with this ID, or has one
// that describes a bare ISO-TP payload, which a single frame does not hold.
func (d *Decoder) Decode(id uint32, extended bool, data []byte, out []Value) (_ []Value, matched bool) {
	m := d.messages[frameKey{id, extended}]
	if m == nil || (m.isotp && !m.prefixed) {
		return out, false
	}
	return m.decode(data, out, true), true
}

// DecodeISOTP is Decode for a reassembled ISO-TP payload, starting at its
// service byte. The switches of a diagnostic answer only repeat what was
// asked, so they are not readings.
func (d *Decoder) DecodeISOTP(id uint32, extended bool, payload []byte, out []Value) (_ []Value, matched bool) {
	m := d.messages[frameKey{id, extended}]
	if m == nil {
		return out, false
	}
	if m.prefixed {
		payload = append([]byte{byte(len(payload))}, payload...)
	}
	return m.decode(payload, out, false), true
}

func (m *decoderMessage) decode(data []byte, out []Value, switches bool) []Value {
	const (
		unknown = iota
		visiting
		present
		absent
	)
	state := make([]uint8, len(m.signals))
	raw := make([]uint64, len(m.signals))
	var resolve func(i int) bool
	resolve = func(i int) bool {
		switch state[i] {
		case present:
			return true
		case absent, visiting:
			return false
		}
		state[i] = visiting
		s := &m.signals[i]
		v, ok := extract(s.bits, data)
		for _, c := range s.conds {
			if !ok {
				break
			}
			ok = resolve(c.sw) && inRanges(raw[c.sw], c.ranges)
		}
		if !ok {
			state[i] = absent
			return false
		}
		raw[i] = v
		state[i] = present
		return true
	}
	for i := range m.signals {
		s := &m.signals[i]
		if !s.stored || (s.isSwitch && !switches) || !resolve(i) {
			continue
		}
		if v, ok := s.physical(raw[i]); ok {
			out = append(out, Value{Name: s.name, Value: v})
		}
	}
	return out
}

func extract(bits []int, data []byte) (uint64, bool) {
	var v uint64
	for i, pos := range bits {
		b := pos / 8
		if b >= len(data) {
			return 0, false
		}
		if data[b]>>(pos%8)&1 == 1 {
			v |= 1 << i
		}
	}
	return v, true
}

func inRanges(v uint64, ranges [][2]uint64) bool {
	for _, r := range ranges {
		if v >= r[0] && v <= r[1] {
			return true
		}
	}
	return false
}

func (s *decoderSignal) physical(raw uint64) (float64, bool) {
	size := len(s.bits)
	var v float64
	switch s.valueType {
	case Float:
		if size == 16 {
			v = halfToFloat(uint16(raw))
		} else {
			v = float64(math.Float32frombits(uint32(raw)))
		}
	case Double:
		v = math.Float64frombits(raw)
	default:
		if s.signed && size < 64 && raw>>(size-1)&1 == 1 {
			v = float64(int64(raw) - int64(1)<<size)
		} else if s.signed {
			v = float64(int64(raw))
		} else {
			v = float64(raw)
		}
	}
	v = v*s.factor + s.offset
	return v, !math.IsNaN(v) && !math.IsInf(v, 0)
}

func halfToFloat(h uint16) float64 {
	sign := 1.0
	if h&0x8000 != 0 {
		sign = -1
	}
	exp := int(h >> 10 & 0x1f)
	frac := float64(h & 0x3ff)
	switch exp {
	case 0:
		return sign * math.Ldexp(frac, -24)
	case 0x1f:
		if frac == 0 {
			return math.Inf(int(sign))
		}
		return math.NaN()
	}
	return sign * math.Ldexp(1+frac/1024, exp-15)
}
