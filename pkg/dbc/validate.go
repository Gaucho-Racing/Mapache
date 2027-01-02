package dbc

import (
	"fmt"
	"slices"
	"strings"
)

// Bits returns the payload bit positions a signal occupies, from its least to
// its most significant bit, numbering bit i of byte b as 8*b+i. Big-endian
// signals start at their most significant bit and continue from bit 7 of the
// next byte, the "sawtooth" order Vector describes.
func (s Signal) Bits() []int {
	bits := make([]int, s.Size)
	if s.ByteOrder == LittleEndian {
		for i := range bits {
			bits[i] = s.StartBit + i
		}
		return bits
	}
	pos := s.StartBit
	for i := s.Size - 1; i >= 0; i-- {
		bits[i] = pos
		if pos%8 == 0 {
			pos += 15
		} else {
			pos--
		}
	}
	return bits
}

func validate(db *Database) []Diagnostic {
	var problems []Diagnostic
	fail := func(line int, format string, args ...any) {
		problems = append(problems, Diagnostic{Line: line, Message: fmt.Sprintf(format, args...)})
	}
	warn := func(line int, format string, args ...any) {
		db.Warnings = append(db.Warnings, Diagnostic{Line: line, Message: fmt.Sprintf(format, args...)})
	}

	nodes := map[string]bool{}
	for _, n := range db.Nodes {
		nodes[n.Name] = true
	}
	checkNode := func(line int, name, role, owner string) {
		if name != "" && !nodes[name] && !isNoNode(name) {
			warn(line, "%s %s of %s is not a listed node", role, name, owner)
		}
	}

	ids := map[uint32]string{}
	names := map[string]bool{}
	for _, m := range db.Messages {
		if prev, ok := ids[m.RawID()]; ok {
			fail(m.line, "messages %s and %s share ID %s", prev, m.Name, m.IDString())
		}
		ids[m.RawID()] = m.Name
		if names[m.Name] {
			fail(m.line, "more than one message is named %s", m.Name)
		}
		names[m.Name] = true
		if m.ISOTP {
			if m.Size > MaxISOTPLen {
				fail(m.line, "message %s is %d bytes; ISO-TP allows at most %d", m.Name, m.Size, MaxISOTPLen)
				continue
			}
			checkNode(m.line, m.Transmitter, "transmitter", m.Name)
			validateSignals(m, fail, warn, checkNode)
			continue
		}
		if m.Size > MaxMessageLen {
			fail(m.line, "message %s is %d bytes; CAN FD allows at most %d", m.Name, m.Size, MaxMessageLen)
			continue
		}
		if m.Size > 8 && !m.FD {
			warn(m.line, "message %s is %d bytes but is not marked as CAN FD", m.Name, m.Size)
		}
		checkNode(m.line, m.Transmitter, "transmitter", m.Name)
		validateSignals(m, fail, warn, checkNode)
	}
	return problems
}

func validateSignals(m Message, fail, warn func(int, string, ...any), checkNode func(int, string, string, string)) {
	seen := map[string]bool{}
	switches := 0
	extended := false
	for _, s := range m.Signals {
		if s.Multiplexer {
			switches++
		}
		if len(s.MultiplexRanges) > 0 {
			extended = true
		}
	}
	if switches > 1 && !extended {
		warn(m.line, "message %s has %d multiplexer switches but no SG_MUL_VAL_ to say which one each signal follows", m.Name, switches)
	}

	occupied := map[int]string{}
	muxed := map[uint64]map[int]string{}
	for i := range m.Signals {
		s := &m.Signals[i]
		owner := fmt.Sprintf("%s.%s", m.Name, s.Name)
		undecodable := func(format string, args ...any) {
			s.Decodable = false
			warn(s.line, format+"; it will not be decoded", args...)
		}
		if seen[s.Name] {
			fail(s.line, "message %s has more than one signal named %s", m.Name, s.Name)
		}
		seen[s.Name] = true
		for _, r := range s.Receivers {
			checkNode(s.line, r, "receiver", owner)
		}
		if s.MultiplexValue != nil && switches == 0 {
			undecodable("signal %s is multiplexed but its message has no multiplexer switch", owner)
			continue
		}
		if s.Factor == 0 {
			warn(s.line, "signal %s has a factor of 0, so it always reads %g", owner, s.Offset)
		}
		if s.Min > s.Max {
			warn(s.line, "signal %s has a minimum above its maximum", owner)
		}
		switch {
		case s.Size == 0 || s.Size > MaxSignalLen:
			undecodable("signal %s is %d bits; signals are 1 to %d bits", owner, s.Size, MaxSignalLen)
			continue
		case s.ValueType == Float && s.Size != 16 && s.Size != 32:
			undecodable("signal %s is a float but %d bits long; floats are 16 or 32 bits", owner, s.Size)
			continue
		case s.ValueType == Double && s.Size != 64:
			undecodable("signal %s is a double but %d bits long; doubles are 64 bits", owner, s.Size)
			continue
		}
		bits := s.Bits()
		if slices.ContainsFunc(bits, func(b int) bool { return b < 0 || b >= m.Size*8 }) {
			undecodable("signal %s (start bit %d, %d bits, %s) does not fit in %d-byte message %s", owner, s.StartBit, s.Size, s.ByteOrder, m.Size, m.Name)
			continue
		}
		if extended {
			continue
		}
		target := occupied
		against := []map[int]string{occupied}
		if s.MultiplexValue != nil {
			if muxed[*s.MultiplexValue] == nil {
				muxed[*s.MultiplexValue] = map[int]string{}
			}
			target = muxed[*s.MultiplexValue]
			against = append(against, target)
		} else {
			for _, layer := range muxed {
				against = append(against, layer)
			}
		}
		if other, ok := firstOverlap(bits, against); ok {
			warn(s.line, "signal %s overlaps %s in message %s", s.Name, other, m.Name)
		}
		for _, b := range bits {
			target[b] = s.Name
		}
	}
}

func firstOverlap(bits []int, layers []map[int]string) (string, bool) {
	for _, b := range bits {
		for _, layer := range layers {
			if other, ok := layer[b]; ok {
				return other, true
			}
		}
	}
	return "", false
}

func isNoNode(name string) bool {
	return strings.EqualFold(name, NoNode)
}
