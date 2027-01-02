package dbc

import (
	"strconv"
	"strings"
)

type signalRef struct {
	message *Message
	index   int
}

// finish attaches the statements that refer to messages, signals, nodes and
// environment variables by name, since DBC allows them in any order.
func (p *parser) finish() {
	db := p.db
	byID := map[uint32]*Message{}
	for _, m := range p.messages {
		byID[m.RawID()] = m
	}
	independent := map[uint32]bool{}
	for _, m := range db.independentMessages {
		independent[m.ID] = true
	}
	known := func(id uint32, line int) *Message {
		if m := byID[id]; m != nil {
			return m
		}
		if !independent[id] {
			p.warn(line, "no message has ID %d", id)
		}
		return nil
	}
	signal := func(id uint32, name string, line int) *Signal {
		m := known(id, line)
		if m == nil {
			return nil
		}
		for i := range m.Signals {
			if m.Signals[i].Name == name {
				return &m.Signals[i]
			}
		}
		p.warn(line, "message %s has no signal %s", m.Name, name)
		return nil
	}
	node := func(name string, line int) *Node {
		for i := range db.Nodes {
			if db.Nodes[i].Name == name {
				return &db.Nodes[i]
			}
		}
		p.warn(line, "no node is named %s", name)
		return nil
	}
	envVar := func(name string, line int) *EnvironmentVar {
		for i := range db.EnvironmentVars {
			if db.EnvironmentVars[i].Name == name {
				return &db.EnvironmentVars[i]
			}
		}
		p.warn(line, "no environment variable is named %s", name)
		return nil
	}

	for name, size := range p.envSizes {
		for i := range db.EnvironmentVars {
			if db.EnvironmentVars[i].Name == name {
				db.EnvironmentVars[i].DataSize = &size
			}
		}
	}

	for _, c := range p.comments {
		switch c.object {
		case ObjectNetwork:
			db.Comment = c.text
		case ObjectNode:
			if n := node(c.name, c.line); n != nil {
				n.Comment = c.text
			}
		case ObjectMessage:
			if m := known(c.id, c.line); m != nil {
				m.Comment = c.text
			}
		case ObjectSignal:
			if s := signal(c.id, c.name, c.line); s != nil {
				s.Comment = c.text
			}
		case ObjectEnvironmentVar:
			if ev := envVar(c.name, c.line); ev != nil {
				ev.Comment = c.text
			}
		}
	}

	for _, t := range p.transmitters {
		if m := known(t.id, t.line); m != nil {
			m.Transmitters = append(m.Transmitters, t.nodes...)
		}
	}

	for _, v := range p.values {
		if v.id == nil {
			if ev := envVar(v.name, v.line); ev != nil {
				ev.ValueDescriptions = v.entries
			}
			continue
		}
		if s := signal(*v.id, v.signal, v.line); s != nil {
			s.ValueDescriptions = v.entries
		}
	}

	for _, v := range p.valueTypes {
		if s := signal(v.id, v.signal, v.line); s != nil {
			s.ValueType = v.kind
		}
	}

	for _, mux := range p.muxes {
		if s := signal(mux.id, mux.signal, mux.line); s != nil {
			s.MultiplexRanges = append(s.MultiplexRanges, mux.rng)
		}
	}

	for _, g := range p.groups {
		if m := known(g.id, g.line); m != nil {
			m.SignalGroups = append(m.SignalGroups, g.group)
		}
	}

	defs := map[string]*AttributeDef{}
	for i := range db.AttributeDefs {
		defs[db.AttributeDefs[i].Name] = &db.AttributeDefs[i]
	}
	resolve := func(name string, value token, line int) string {
		def := defs[name]
		if def == nil {
			p.warn(line, "attribute %s has no definition", name)
			return value.text
		}
		if def.Kind == AttrEnum && value.kind == tokNumber {
			i, err := strconv.Atoi(value.text)
			if err != nil || i < 0 || i >= len(def.Values) {
				p.warn(line, "attribute %s has no enum value %s", name, value.text)
				return value.text
			}
			return def.Values[i]
		}
		return value.text
	}

	for _, d := range p.defaults {
		def := defs[d.name]
		if def == nil {
			p.warn(d.line, "attribute %s has a default but no definition", d.name)
			continue
		}
		v := resolve(d.name, d.value, d.line)
		def.Default = &v
	}

	for _, a := range p.attrs {
		v := resolve(a.name, a.value, a.line)
		attr := Attribute{Name: a.name, Value: v}
		switch a.object {
		case ObjectNetwork:
			db.Attributes = append(db.Attributes, attr)
		case ObjectNode:
			if n := node(a.target, a.line); n != nil {
				n.Attributes = append(n.Attributes, attr)
			}
		case ObjectMessage:
			if m := known(a.id, a.line); m != nil {
				m.Attributes = append(m.Attributes, attr)
			}
		case ObjectSignal:
			if s := signal(a.id, a.target, a.line); s != nil {
				s.Attributes = append(s.Attributes, attr)
			}
		case ObjectEnvironmentVar:
			if ev := envVar(a.target, a.line); ev != nil {
				ev.Attributes = append(ev.Attributes, attr)
			}
		}
	}

	for _, r := range p.relAttrs {
		r.rel.Value = resolve(r.rel.Name, r.value, r.value.line)
		db.RelationAttributes = append(db.RelationAttributes, r.rel)
	}

	for _, m := range p.messages {
		if v, ok := attributeOf(m.Attributes, defs, "GenMsgCycleTime"); ok {
			if ms, err := strconv.ParseFloat(v, 64); err == nil && ms > 0 {
				n := int64(ms)
				m.CycleTime = &n
			}
		}
		if v, ok := attributeOf(m.Attributes, defs, "VFrameFormat"); ok {
			m.FD = strings.HasSuffix(v, "_FD")
		}
		if v, ok := attributeOf(m.Attributes, defs, "TransportProtocolType"); ok {
			m.ISOTP = strings.EqualFold(v, "ISOTP")
		}
		for i := range m.Signals {
			s := &m.Signals[i]
			if v, ok := attributeOf(s.Attributes, defs, "GenSigStartValue"); ok {
				if f, err := strconv.ParseFloat(v, 64); err == nil {
					s.StartValue = &f
				}
			}
		}
		db.Messages = append(db.Messages, *m)
	}
}

// attributeOf returns an object's value for an attribute, falling back to the
// definition's default.
func attributeOf(attrs []Attribute, defs map[string]*AttributeDef, name string) (string, bool) {
	for _, a := range attrs {
		if a.Name == name {
			return a.Value, true
		}
	}
	if def := defs[name]; def != nil && def.Default != nil {
		return *def.Default, true
	}
	return "", false
}
