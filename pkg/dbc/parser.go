package dbc

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

var keywords = map[string]bool{
	"VERSION": true, "NS_": true, "NS_DESC_": true, "BS_": true, "BU_": true, "VAL_TABLE_": true,
	"BO_": true, "SG_": true, "BO_TX_BU_": true, "EV_": true, "ENVVAR_DATA_": true, "EV_DATA_": true,
	"SGTYPE_": true, "SGTYPE_VAL_": true, "SIG_TYPE_REF_": true, "SIGTYPE_VALTYPE_": true, "CM_": true,
	"BA_DEF_": true, "BA_DEF_REL_": true, "BA_DEF_DEF_": true, "BA_DEF_DEF_REL_": true, "BA_DEF_SGTYPE_": true,
	"BA_": true, "BA_REL_": true, "BA_SGTYPE_": true, "VAL_": true, "CAT_DEF_": true, "CAT_": true,
	"FILTER": true, "SIG_GROUP_": true, "SIG_VALTYPE_": true, "SG_MUL_VAL_": true,
	"BU_SG_REL_": true, "BU_BO_REL_": true, "BU_EV_REL_": true,
}

type pendingComment struct {
	object ObjectType
	name   string
	id     uint32
	text   string
	line   int
}

type pendingAttr struct {
	name   string
	object ObjectType
	target string
	id     uint32
	value  token
	line   int
}

type pendingValues struct {
	id      *uint32
	name    string
	signal  string
	entries []ValueDescription
	line    int
}

type pendingValueType struct {
	id     uint32
	signal string
	kind   ValueType
	line   int
}

type pendingMux struct {
	id     uint32
	signal string
	rng    MultiplexRange
	line   int
}

type pendingGroup struct {
	id    uint32
	group SignalGroup
	line  int
}

type pendingTransmitters struct {
	id    uint32
	nodes []string
	line  int
}

type pendingDefault struct {
	name  string
	value token
	line  int
}

type pendingRelAttr struct {
	rel   RelationAttribute
	value token
}

type parser struct {
	toks         []token
	pos          int
	db           *Database
	current      *Message
	comments     []pendingComment
	attrs        []pendingAttr
	defaults     []pendingDefault
	relAttrs     []pendingRelAttr
	values       []pendingValues
	valueTypes   []pendingValueType
	muxes        []pendingMux
	groups       []pendingGroup
	transmitters []pendingTransmitters
	envSizes     map[string]uint64
	messages     []*Message
}

// Parse reads a DBC file. It returns a *SyntaxError when the file cannot be
// read as DBC and a *ValidationError when it reads but cannot be decoded
// with; anything less is kept in Database.Warnings.
func Parse(src []byte) (*Database, error) {
	tokens, err := lex(decodeText(src))
	if err != nil {
		return nil, err
	}
	p := &parser{toks: tokens, db: &Database{}, envSizes: map[string]uint64{}}
	if err := p.run(); err != nil {
		return nil, err
	}
	p.finish()
	if problems := validate(p.db); len(problems) > 0 {
		return nil, &ValidationError{Problems: problems}
	}
	assignSignalNames(p.db)
	warnUnaskable(p.db)
	return p.db, nil
}

func (p *parser) run() (err error) {
	defer func() {
		if r := recover(); r != nil {
			syntax, ok := r.(*SyntaxError)
			if !ok {
				panic(r)
			}
			err = syntax
		}
	}()
	for p.peek().kind != tokEOF {
		p.statement()
	}
	return nil
}

func (p *parser) peek() token { return p.toks[p.pos] }

func (p *parser) next() token {
	t := p.toks[p.pos]
	if t.kind != tokEOF {
		p.pos++
	}
	return t
}

func (p *parser) fail(t token, format string, args ...any) {
	panic(&SyntaxError{Line: t.line, Column: t.col, Message: fmt.Sprintf(format, args...)})
}

func (p *parser) warn(line int, format string, args ...any) {
	p.db.Warnings = append(p.db.Warnings, Diagnostic{Line: line, Message: fmt.Sprintf(format, args...)})
}

func (p *parser) isPunct(s string) bool {
	t := p.peek()
	return t.kind == tokPunct && t.text == s
}

func (p *parser) accept(s string) bool {
	if p.isPunct(s) {
		p.next()
		return true
	}
	return false
}

func (p *parser) expect(s string) token {
	t := p.next()
	if t.kind != tokPunct || t.text != s {
		p.fail(t, "expected %q, found %s", s, t)
	}
	return t
}

func (p *parser) ident(what string) string {
	t := p.next()
	if t.kind != tokIdent || keywords[t.text] {
		p.fail(t, "expected %s, found %s", what, t)
	}
	return t.text
}

func (p *parser) str(what string) string {
	t := p.next()
	if t.kind != tokString {
		p.fail(t, "expected %s in quotes, found %s", what, t)
	}
	return t.text
}

func (p *parser) number(what string) float64 {
	start := p.peek()
	sign := 1.0
	if p.accept("-") {
		sign = -1
	} else {
		p.accept("+")
	}
	t := p.next()
	if t.kind != tokNumber {
		p.fail(start, "expected %s, found %s", what, t)
	}
	v, err := strconv.ParseFloat(t.text, 64)
	if err != nil {
		p.fail(t, "invalid %s %q", what, t.text)
	}
	return sign * v
}

func (p *parser) unsigned(what string, max uint64) uint64 {
	t := p.next()
	if t.kind != tokNumber {
		p.fail(t, "expected %s, found %s", what, t)
	}
	v, err := strconv.ParseUint(t.text, 10, 64)
	if err != nil || v > max {
		p.fail(t, "invalid %s %q", what, t.text)
	}
	return v
}

func (p *parser) wholeNumber(what string) int64 {
	start := p.peek()
	v := p.number(what)
	if v != math.Trunc(v) || v < math.MinInt64 || v > math.MaxInt64 {
		p.fail(start, "%s must be a whole number", what)
	}
	return int64(v)
}

func (p *parser) messageID() uint32 {
	return uint32(p.unsigned("message ID", math.MaxUint32))
}

// value reads an attribute value: a quoted string or a signed number, kept as
// a token so enums can be resolved once every definition is known.
func (p *parser) value() token {
	t := p.peek()
	switch {
	case t.kind == tokString:
		return p.next()
	case t.kind == tokIdent && !keywords[t.text]:
		v := p.next()
		v.kind = tokString
		return v
	case t.kind == tokNumber || (t.kind == tokPunct && (t.text == "-" || t.text == "+")):
		v := p.number("value")
		return token{kind: tokNumber, text: formatNumber(v), line: t.line, col: t.col}
	}
	p.fail(t, "expected a value, found %s", t)
	return token{}
}

func objectKeyword(t token) bool {
	return t.kind == tokIdent && (t.text == "BU_" || t.text == "BO_" || t.text == "SG_" || t.text == "EV_")
}

func (p *parser) end() {
	if !p.closed() {
		p.fail(p.peek(), "expected %q, found %s", ";", p.peek())
	}
}

// closed consumes the semicolon ending a statement. Some tools leave it out,
// so the start of the next statement also ends one, with a warning.
func (p *parser) closed() bool {
	if p.accept(";") {
		return true
	}
	if p.atStatementBoundary() {
		p.warn(p.toks[p.pos-1].line, "missing %q at the end of a statement", ";")
		return true
	}
	return false
}

// atStatementBoundary reports whether the next token begins a new statement,
// for lists DBC leaves unterminated.
func (p *parser) atStatementBoundary() bool {
	t := p.peek()
	return t.kind == tokEOF || (t.kind == tokIdent && keywords[t.text] && t.lineStart)
}

func (p *parser) statement() {
	t := p.peek()
	if t.kind != tokIdent {
		p.next()
		p.warn(t.line, "skipped unexpected %s", t)
		return
	}
	if t.text != "SG_" {
		p.current = nil
	}
	switch t.text {
	case "VERSION":
		p.next()
		p.db.Version = p.str("version")
	case "NS_":
		p.newSymbols()
	case "BS_":
		p.bitTiming()
	case "BU_":
		p.nodes()
	case "VAL_TABLE_":
		p.valueTable()
	case "BO_":
		p.message()
	case "SG_":
		p.signal()
	case "BO_TX_BU_":
		p.messageTransmitters()
	case "EV_":
		p.environmentVar()
	case "ENVVAR_DATA_", "EV_DATA_":
		p.next()
		name := p.ident("environment variable name")
		p.expect(":")
		p.envSizes[name] = p.unsigned("data size", math.MaxUint32)
		p.end()
	case "CM_":
		p.comment()
	case "BA_DEF_", "BA_DEF_REL_":
		p.attributeDef()
	case "BA_DEF_DEF_", "BA_DEF_DEF_REL_":
		p.next()
		name := p.str("attribute name")
		p.defaults = append(p.defaults, pendingDefault{name: name, value: p.value(), line: t.line})
		p.end()
	case "BA_":
		p.attribute()
	case "BA_REL_":
		p.relationAttribute()
	case "VAL_":
		p.valueDescriptions()
	case "SIG_VALTYPE_":
		p.signalValueType()
	case "SG_MUL_VAL_":
		p.multiplexValues()
	case "SIG_GROUP_":
		p.signalGroup()
	default:
		p.skip(t)
	}
}

// skip passes over a statement this parser does not model, up to its
// semicolon or the next statement, whichever comes first.
func (p *parser) skip(t token) {
	p.next()
	for {
		if p.atStatementBoundary() {
			break
		}
		if p.next().text == ";" {
			break
		}
	}
	if keywords[t.text] {
		p.warn(t.line, "ignored %s, which is not supported", t.text)
	} else {
		p.warn(t.line, "ignored unknown statement %s", t.text)
	}
}

func (p *parser) newSymbols() {
	p.next()
	p.expect(":")
	for {
		t := p.peek()
		if t.kind == tokEOF {
			return
		}
		if t.kind == tokIdent && (t.text == "BS_" || t.text == "BU_" || t.text == "BO_") {
			return
		}
		p.next()
		if t.kind == tokIdent {
			p.db.NewSymbols = append(p.db.NewSymbols, t.text)
		}
	}
}

func (p *parser) bitTiming() {
	p.next()
	p.expect(":")
	if p.peek().kind != tokNumber {
		return
	}
	bt := &BitTiming{Baudrate: p.unsigned("baudrate", math.MaxUint32)}
	if p.accept(":") {
		bt.BTR1 = p.unsigned("BTR1", math.MaxUint32)
		p.expect(",")
		bt.BTR2 = p.unsigned("BTR2", math.MaxUint32)
	}
	p.db.BitTiming = bt
}

func (p *parser) nodes() {
	t := p.next()
	p.expect(":")
	seen := map[string]bool{}
	for _, n := range p.db.Nodes {
		seen[n.Name] = true
	}
	for p.peek().kind == tokIdent && !keywords[p.peek().text] {
		name := p.next().text
		if seen[name] {
			p.warn(t.line, "node %s is listed twice", name)
			continue
		}
		seen[name] = true
		p.db.Nodes = append(p.db.Nodes, Node{Name: name})
	}
}

func (p *parser) descriptions() []ValueDescription {
	var out []ValueDescription
	for !p.closed() {
		v := p.wholeNumber("value")
		out = append(out, ValueDescription{Value: v, Description: p.str("value description")})
	}
	return out
}

func (p *parser) valueTable() {
	p.next()
	name := p.ident("value table name")
	p.db.ValueTables = append(p.db.ValueTables, ValueTable{Name: name, Values: p.descriptions()})
}

func (p *parser) message() {
	t := p.next()
	raw := p.messageID()
	name := p.ident("message name")
	p.expect(":")
	size := p.unsigned("message size", math.MaxUint32)
	transmitter := ""
	if !p.atStatementBoundary() && p.peek().kind == tokIdent && !p.peek().lineStart {
		transmitter = p.ident("transmitter")
	}
	m := &Message{Name: name, Size: int(size), Transmitter: transmitter, line: t.line}
	switch {
	case name == IndependentMessageName:
		m.ID = raw
		p.db.independentMessages = append(p.db.independentMessages, *m)
		p.current = m
		return
	case raw&extendedFlag != 0:
		m.Extended = true
		m.ID = raw &^ extendedFlag
		if m.ID > MaxExtendedID {
			p.fail(t, "message %s has extended ID %d, beyond 29 bits", name, m.ID)
		}
	default:
		m.ID = raw
		if m.ID > MaxStandardID {
			p.warn(t.line, "message %s has standard ID 0x%X, beyond 11 bits; extended IDs need bit 31 set", name, m.ID)
		}
	}
	p.messages = append(p.messages, m)
	p.current = m
}

func (p *parser) signal() {
	t := p.next()
	if p.current == nil {
		p.fail(t, "signal outside a message")
	}
	s := Signal{Name: p.ident("signal name"), ValueType: Integer, Decodable: true, line: t.line}
	if p.peek().kind == tokIdent {
		mux := p.next()
		if mux.text == "m" {
			s.Multiplexer = true
			p.warn(t.line, "signal %s is marked m with no value; read it as the multiplexer switch M", s.Name)
		} else if err := parseMux(mux.text, &s); err != nil {
			p.fail(mux, "%v", err)
		}
	}
	p.expect(":")
	s.StartBit = int(p.unsigned("start bit", math.MaxInt32))
	p.expect("|")
	s.Size = int(p.unsigned("signal size", math.MaxInt32))
	p.expect("@")
	order := p.next()
	switch {
	case order.kind == tokNumber && order.text == "1":
		s.ByteOrder = LittleEndian
	case order.kind == tokNumber && order.text == "0":
		s.ByteOrder = BigEndian
	default:
		p.fail(order, "byte order must be 0 or 1, found %s", order)
	}
	sign := p.next()
	switch {
	case sign.kind == tokPunct && sign.text == "+":
	case sign.kind == tokPunct && sign.text == "-":
		s.Signed = true
	default:
		p.fail(sign, "value type must be + or -, found %s", sign)
	}
	p.expect("(")
	s.Factor = p.number("factor")
	p.expect(",")
	s.Offset = p.number("offset")
	p.expect(")")
	p.expect("[")
	s.Min = p.number("minimum")
	p.expect("|")
	s.Max = p.number("maximum")
	p.expect("]")
	s.Unit = p.str("unit")
	for !p.atStatementBoundary() && !p.peek().lineStart {
		if p.accept(",") {
			continue
		}
		s.Receivers = append(s.Receivers, p.ident("receiver"))
	}
	p.current.Signals = append(p.current.Signals, s)
}

func parseMux(text string, s *Signal) error {
	if text == "M" {
		s.Multiplexer = true
		return nil
	}
	rest, ok := strings.CutPrefix(text, "m")
	if !ok {
		return fmt.Errorf("invalid multiplexer indicator %q", text)
	}
	if switching, ok := strings.CutSuffix(rest, "M"); ok {
		s.Multiplexer = true
		rest = switching
	}
	v, err := strconv.ParseUint(rest, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid multiplexer indicator %q", text)
	}
	s.MultiplexValue = &v
	return nil
}

func (p *parser) nodeList() []string {
	var nodes []string
	for !p.closed() {
		if p.accept(",") {
			continue
		}
		nodes = append(nodes, p.ident("node name"))
	}
	return nodes
}

func (p *parser) messageTransmitters() {
	t := p.next()
	id := p.messageID()
	p.expect(":")
	p.transmitters = append(p.transmitters, pendingTransmitters{id: id, nodes: p.nodeList(), line: t.line})
}

func (p *parser) environmentVar() {
	p.next()
	ev := EnvironmentVar{Name: p.ident("environment variable name")}
	p.expect(":")
	switch kind := p.unsigned("environment variable type", 2); kind {
	case 0:
		ev.Type = "integer"
	case 1:
		ev.Type = "float"
	default:
		ev.Type = "string"
	}
	p.expect("[")
	ev.Min = p.number("minimum")
	p.expect("|")
	ev.Max = p.number("maximum")
	p.expect("]")
	ev.Unit = p.str("unit")
	ev.Initial = p.number("initial value")
	ev.ID = p.unsigned("environment variable ID", math.MaxUint32)
	access := p.next()
	if access.kind != tokIdent || !strings.HasPrefix(strings.ToUpper(access.text), "DUMMY_NODE_VECTOR") {
		p.fail(access, "expected an access type, found %s", access)
	}
	ev.Access = environmentAccess(access.text)
	ev.Nodes = p.nodeList()
	p.db.EnvironmentVars = append(p.db.EnvironmentVars, ev)
}

func environmentAccess(text string) string {
	code := strings.TrimPrefix(strings.ToUpper(text), "DUMMY_NODE_VECTOR")
	n, err := strconv.ParseUint(code, 16, 32)
	if err != nil {
		return text
	}
	access := []string{"unrestricted", "read", "write", "read_write"}[n&3]
	if n&0x8000 != 0 {
		return access + "_string"
	}
	return access
}

func (p *parser) comment() {
	t := p.next()
	c := pendingComment{line: t.line}
	if p.peek().kind == tokNumber {
		id := p.messageID()
		p.str("comment")
		p.end()
		p.warn(t.line, "ignored a comment for message ID %d that does not say it is for BO_", id)
		return
	}
	if objectKeyword(p.peek()) {
		obj := p.next()
		switch obj.text {
		case "BU_":
			c.object, c.name = ObjectNode, p.ident("node name")
		case "BO_":
			c.object, c.id = ObjectMessage, p.messageID()
		case "SG_":
			c.object, c.id = ObjectSignal, p.messageID()
			if p.peek().kind == tokString {
				p.str("comment")
				p.end()
				p.warn(t.line, "ignored a signal comment for message ID %d that names no signal", c.id)
				return
			}
			c.name = p.ident("signal name")
		case "EV_":
			c.object, c.name = ObjectEnvironmentVar, p.ident("environment variable name")
		default:
			p.fail(obj, "unknown comment target %s", obj)
		}
	}
	c.text = p.str("comment")
	p.end()
	p.comments = append(p.comments, c)
}

func (p *parser) attributeDef() {
	t := p.next()
	def := AttributeDef{}
	if p.peek().kind == tokIdent {
		obj := p.next()
		def.Object = ObjectType(obj.text)
		valid := map[ObjectType]bool{ObjectNode: true, ObjectMessage: true, ObjectSignal: true, ObjectEnvironmentVar: true}
		if t.text == "BA_DEF_REL_" {
			valid = map[ObjectType]bool{ObjectNodeSignal: true, ObjectNodeMessage: true, ObjectNodeEnvVar: true}
		}
		if !valid[def.Object] {
			p.fail(obj, "unknown attribute object type %s", obj)
		}
	}
	def.Name = p.str("attribute name")
	kind := p.next()
	def.Kind = AttributeKind(kind.text)
	switch def.Kind {
	case AttrInt, AttrHex, AttrFloat:
		lo, hi := p.number("minimum"), p.number("maximum")
		def.Min, def.Max = &lo, &hi
	case AttrString:
	case AttrEnum:
		for !p.closed() {
			if p.accept(",") {
				continue
			}
			def.Values = append(def.Values, p.str("enum value"))
		}
	default:
		p.fail(kind, "unknown attribute type %s", kind)
	}
	if def.Kind != AttrEnum {
		p.end()
	}
	for _, existing := range p.db.AttributeDefs {
		if existing.Name == def.Name && existing.Object == def.Object {
			p.warn(t.line, "attribute %s is defined twice", def.Name)
			return
		}
	}
	p.db.AttributeDefs = append(p.db.AttributeDefs, def)
}

func (p *parser) attribute() {
	t := p.next()
	a := pendingAttr{name: p.str("attribute name"), line: t.line}
	if objectKeyword(p.peek()) {
		obj := p.next()
		switch obj.text {
		case "BU_":
			a.object, a.target = ObjectNode, p.ident("node name")
		case "BO_":
			a.object, a.id = ObjectMessage, p.messageID()
		case "SG_":
			a.object, a.id = ObjectSignal, p.messageID()
			a.target = p.ident("signal name")
		case "EV_":
			a.object, a.target = ObjectEnvironmentVar, p.ident("environment variable name")
		default:
			p.fail(obj, "unknown attribute target %s", obj)
		}
	}
	a.value = p.value()
	p.end()
	p.attrs = append(p.attrs, a)
}

func (p *parser) relationAttribute() {
	p.next()
	rel := RelationAttribute{Name: p.str("attribute name")}
	obj := p.next()
	rel.Object = ObjectType(obj.text)
	switch rel.Object {
	case ObjectNodeSignal:
		rel.Node = p.ident("node name")
		if kw := p.next(); kw.text != "SG_" {
			p.fail(kw, "expected SG_, found %s", kw)
		}
		id := p.messageID()
		rel.MessageID = &id
		rel.Signal = p.ident("signal name")
	case ObjectNodeMessage:
		rel.Node = p.ident("node name")
		id := p.messageID()
		rel.MessageID = &id
	case ObjectNodeEnvVar:
		rel.Node = p.ident("node name")
		rel.EnvVar = p.ident("environment variable name")
	default:
		p.fail(obj, "unknown relation %s", obj)
	}
	value := p.value()
	p.end()
	p.relAttrs = append(p.relAttrs, pendingRelAttr{rel: rel, value: value})
}

func (p *parser) valueDescriptions() {
	t := p.next()
	v := pendingValues{line: t.line}
	if p.peek().kind == tokNumber {
		id := p.messageID()
		v.id = &id
		v.signal = p.ident("signal name")
	} else {
		v.name = p.ident("environment variable name")
	}
	v.entries = p.descriptions()
	p.values = append(p.values, v)
}

func (p *parser) signalValueType() {
	t := p.next()
	v := pendingValueType{id: p.messageID(), signal: p.ident("signal name"), line: t.line}
	p.accept(":")
	kind := p.next()
	switch kind.text {
	case "0":
		v.kind = Integer
	case "1":
		v.kind = Float
	case "2":
		v.kind = Double
	default:
		p.fail(kind, "signal value type must be 0, 1 or 2, found %s", kind)
	}
	p.end()
	p.valueTypes = append(p.valueTypes, v)
}

func (p *parser) multiplexValues() {
	t := p.next()
	id := p.messageID()
	signal := p.ident("signal name")
	sw := p.ident("multiplexer switch name")
	for !p.closed() {
		if p.accept(",") {
			continue
		}
		lo := p.unsigned("multiplexer value", math.MaxUint64)
		p.expect("-")
		hi := p.unsigned("multiplexer value", math.MaxUint64)
		p.muxes = append(p.muxes, pendingMux{id: id, signal: signal, rng: MultiplexRange{Switch: sw, Low: lo, High: hi}, line: t.line})
	}
}

func (p *parser) signalGroup() {
	t := p.next()
	g := pendingGroup{id: p.messageID(), line: t.line}
	g.group.Name = p.ident("signal group name")
	g.group.Repetitions = p.unsigned("repetitions", math.MaxUint32)
	p.expect(":")
	g.group.Signals = p.nodeList()
	p.groups = append(p.groups, g)
}

func formatNumber(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}
