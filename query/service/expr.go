package service

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Node is one piece of a parsed metric expression.
type Node interface{ node() }

type Number struct{ Value float64 }

type Duration struct{ Value time.Duration }

type String struct{ Value string }

// Ref reads one signal, aggregated into each bucket with Agg.
type Ref struct {
	Agg      string
	Name     string
	Filters  []Filter
	Interval time.Duration
	Fill     string
}

type Filter struct {
	Key    string
	Value  string
	Negate bool
}

// Var is another query of the same request, by name.
type Var struct{ Name string }

type Unary struct {
	Op string
	X  Node
}

type Binary struct {
	Op   string
	L, R Node
}

type Call struct {
	Fn   string
	Args []Node
}

func (Number) node()   {}
func (Duration) node() {}
func (String) node()   {}
func (*Ref) node()     {}
func (Var) node()      {}
func (Unary) node()    {}
func (Binary) node()   {}
func (Call) node()     {}

// Aggs are how a ref turns the readings in one bucket into one value.
var Aggs = []string{"avg", "min", "max", "sum", "count", "first", "last", "stddev", "median",
	"p50", "p75", "p90", "p95", "p99"}

var FilterKeys = []string{"device", "upload", "schema"}

var FillModes = []string{"null", "zero", "last", "linear"}

type tokenKind int

const (
	tEOF tokenKind = iota
	tWord
	tString
	tOp
)

type token struct {
	kind tokenKind
	text string
	pos  int
}

// ParseError points at the column in the expression it failed on.
type ParseError struct {
	Pos     int
	Message string
}

func (e *ParseError) Error() string { return fmt.Sprintf("at column %d: %s", e.Pos+1, e.Message) }

var twoCharOps = []string{"==", "!=", "<=", ">=", "&&", "||"}

func lex(src string) ([]token, error) {
	var out []token
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case isWordByte(c):
			j := i
			for j < len(src) && isWordByte(src[j]) {
				j++
			}
			out = append(out, token{tWord, src[i:j], i})
			i = j
		case c == '\'' || c == '"':
			j := i + 1
			for j < len(src) && src[j] != c {
				j++
			}
			if j == len(src) {
				return nil, &ParseError{i, "unterminated string"}
			}
			out = append(out, token{tString, src[i+1 : j], i})
			i = j + 1
		default:
			if i+1 < len(src) && slices.Contains(twoCharOps, src[i:i+2]) {
				out = append(out, token{tOp, src[i : i+2], i})
				i += 2
				continue
			}
			if !strings.ContainsRune("+-*/%(){},:.$!<>", rune(c)) {
				return nil, &ParseError{i, fmt.Sprintf("unexpected character %q", c)}
			}
			out = append(out, token{tOp, string(c), i})
			i++
		}
	}
	return append(out, token{tEOF, "", len(src)}), nil
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

type parser struct {
	toks []token
	i    int
}

// Parse reads one metric expression.
func Parse(src string) (Node, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	n, err := p.or()
	if err != nil {
		return nil, err
	}
	if t := p.peek(); t.kind != tEOF {
		return nil, &ParseError{t.pos, fmt.Sprintf("unexpected %q", t.text)}
	}
	return n, nil
}

func (p *parser) peek() token { return p.toks[p.i] }
func (p *parser) peekAt(n int) token {
	if p.i+n < len(p.toks) {
		return p.toks[p.i+n]
	}
	return p.toks[len(p.toks)-1]
}
func (p *parser) next() token { t := p.toks[p.i]; p.i++; return t }

func (p *parser) isOp(ops ...string) bool {
	t := p.peek()
	return t.kind == tOp && slices.Contains(ops, t.text)
}

func (p *parser) isWord(words ...string) bool {
	t := p.peek()
	return t.kind == tWord && slices.Contains(words, strings.ToLower(t.text))
}

func (p *parser) expect(op string) error {
	t := p.next()
	if t.kind != tOp || t.text != op {
		return &ParseError{t.pos, fmt.Sprintf("expected %q, found %s", op, describe(t))}
	}
	return nil
}

func describe(t token) string {
	if t.kind == tEOF {
		return "the end of the expression"
	}
	return strconv.Quote(t.text)
}

func (p *parser) binary(nextLevel func() (Node, error), match func() (string, bool)) (Node, error) {
	l, err := nextLevel()
	if err != nil {
		return nil, err
	}
	for {
		op, ok := match()
		if !ok {
			return l, nil
		}
		p.next()
		r, err := nextLevel()
		if err != nil {
			return nil, err
		}
		l = Binary{Op: op, L: l, R: r}
	}
}

func (p *parser) or() (Node, error) {
	return p.binary(p.and, func() (string, bool) {
		if p.isOp("||") || p.isWord("or") {
			return "||", true
		}
		return "", false
	})
}

func (p *parser) and() (Node, error) {
	return p.binary(p.compare, func() (string, bool) {
		if p.isOp("&&") || p.isWord("and") {
			return "&&", true
		}
		return "", false
	})
}

func (p *parser) compare() (Node, error) {
	return p.binary(p.additive, func() (string, bool) {
		if p.isOp("==", "!=", "<", "<=", ">", ">=") {
			return p.peek().text, true
		}
		return "", false
	})
}

func (p *parser) additive() (Node, error) {
	return p.binary(p.multiplicative, func() (string, bool) {
		if p.isOp("+", "-") {
			return p.peek().text, true
		}
		return "", false
	})
}

func (p *parser) multiplicative() (Node, error) {
	return p.binary(p.unary, func() (string, bool) {
		if p.isOp("*", "/", "%") {
			return p.peek().text, true
		}
		return "", false
	})
}

func (p *parser) unary() (Node, error) {
	if p.isOp("-", "!") || p.isWord("not") {
		op := p.next().text
		if op == "not" || op == "NOT" {
			op = "!"
		}
		x, err := p.unary()
		if err != nil {
			return nil, err
		}
		if n, ok := x.(Number); ok && op == "-" {
			return Number{-n.Value}, nil
		}
		return Unary{Op: op, X: x}, nil
	}
	return p.primary()
}

var durationLiteral = regexp.MustCompile(`^([0-9.]+)(us|ms|s|m|h|d)$`)

func (p *parser) primary() (Node, error) {
	t := p.peek()
	switch {
	case t.kind == tOp && t.text == "(":
		p.next()
		n, err := p.or()
		if err != nil {
			return nil, err
		}
		return n, p.expect(")")
	case t.kind == tOp && t.text == "$":
		p.next()
		name := p.next()
		if name.kind != tWord {
			return nil, &ParseError{name.pos, "expected a query name after $"}
		}
		return Var{Name: name.text}, nil
	case t.kind == tString:
		p.next()
		return String{t.text}, nil
	case t.kind == tWord && t.text[0] >= '0' && t.text[0] <= '9':
		return p.number()
	case t.kind == tWord:
		if next := p.peekAt(1); next.kind == tOp && next.text == "(" {
			return p.call()
		}
		return p.ref()
	}
	return nil, &ParseError{t.pos, fmt.Sprintf("expected a value, found %s", describe(t))}
}

func (p *parser) number() (Node, error) {
	t := p.next()
	text := t.text
	if p.isOp(".") && p.peekAt(1).kind == tWord {
		frac := p.peekAt(1).text
		if frac[0] >= '0' && frac[0] <= '9' {
			p.next()
			p.next()
			text += "." + frac
		}
	}
	if m := durationLiteral.FindStringSubmatch(text); m != nil {
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return nil, &ParseError{t.pos, "invalid duration " + text}
		}
		return Duration{time.Duration(v * float64(unitOf(m[2])))}, nil
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil, &ParseError{t.pos, "invalid number " + text}
	}
	return Number{v}, nil
}

func unitOf(u string) time.Duration {
	switch u {
	case "us":
		return time.Microsecond
	case "ms":
		return time.Millisecond
	case "s":
		return time.Second
	case "m":
		return time.Minute
	case "h":
		return time.Hour
	}
	return 24 * time.Hour
}

func (p *parser) call() (Node, error) {
	t := p.next()
	fn := strings.ToLower(t.text)
	if _, ok := functions[fn]; !ok {
		return nil, &ParseError{t.pos, fmt.Sprintf("unknown function %s", t.text)}
	}
	args, err := p.args()
	if err != nil {
		return nil, err
	}
	if err := functions[fn].check(args); err != nil {
		return nil, &ParseError{t.pos, fmt.Sprintf("%s: %s", fn, err)}
	}
	return Call{Fn: fn, Args: args}, nil
}

func (p *parser) args() ([]Node, error) {
	if err := p.expect("("); err != nil {
		return nil, err
	}
	var args []Node
	if p.isOp(")") {
		p.next()
		return args, nil
	}
	for {
		a, err := p.or()
		if err != nil {
			return nil, err
		}
		args = append(args, a)
		if p.isOp(",") {
			p.next()
			continue
		}
		return args, p.expect(")")
	}
}

var methods = []string{"rollup", "fill"}

func (p *parser) ref() (Node, error) {
	r := &Ref{Agg: "avg"}
	start := p.peek()
	if next := p.peekAt(1); next.kind == tOp && next.text == ":" && slices.Contains(Aggs, strings.ToLower(start.text)) {
		r.Agg = strings.ToLower(start.text)
		p.next()
		p.next()
	}
	first := p.next()
	if first.kind != tWord {
		return nil, &ParseError{first.pos, fmt.Sprintf("expected a signal name, found %s", describe(first))}
	}
	parts := []string{first.text}
	for p.isOp(".") {
		seg := p.peekAt(1)
		if seg.kind != tWord {
			return nil, &ParseError{seg.pos, "expected a name segment after ."}
		}
		if after := p.peekAt(2); slices.Contains(methods, seg.text) && after.kind == tOp && after.text == "(" {
			break
		}
		p.next()
		p.next()
		parts = append(parts, seg.text)
	}
	r.Name = strings.Join(parts, ".")
	if r.Name != strings.ToLower(r.Name) {
		return nil, &ParseError{first.pos, fmt.Sprintf("signal names are lowercase; did you mean %s?", strings.ToLower(r.Name))}
	}
	if p.isOp("{") {
		if err := p.filters(r); err != nil {
			return nil, err
		}
	}
	for p.isOp(".") {
		p.next()
		m := p.next()
		args, err := p.args()
		if err != nil {
			return nil, err
		}
		if err := applyMethod(r, m.text, args); err != nil {
			return nil, &ParseError{m.pos, err.Error()}
		}
	}
	return r, nil
}

func (p *parser) filters(r *Ref) error {
	p.next()
	for !p.isOp("}") {
		negate := false
		if p.isOp("!") {
			p.next()
			negate = true
		}
		key := p.next()
		if key.kind != tWord || !slices.Contains(FilterKeys, key.text) {
			return &ParseError{key.pos, fmt.Sprintf("filter on one of %s", strings.Join(FilterKeys, ", "))}
		}
		if err := p.expect(":"); err != nil {
			return err
		}
		v := p.next()
		if v.kind != tWord && v.kind != tString {
			return &ParseError{v.pos, "expected a filter value"}
		}
		r.Filters = append(r.Filters, Filter{Key: key.text, Value: v.text, Negate: negate})
		if p.isOp(",") {
			p.next()
			continue
		}
		if !p.isOp("}") {
			t := p.peek()
			return &ParseError{t.pos, fmt.Sprintf("expected , or } in filters, found %s", describe(t))}
		}
	}
	p.next()
	return nil
}

func applyMethod(r *Ref, name string, args []Node) error {
	switch name {
	case "rollup":
		if len(args) == 0 || len(args) > 2 {
			return fmt.Errorf("rollup takes an aggregation and an optional interval")
		}
		for _, a := range args {
			switch v := a.(type) {
			case *Ref:
				if !slices.Contains(Aggs, v.Name) {
					return fmt.Errorf("rollup aggregation must be one of %s", strings.Join(Aggs, ", "))
				}
				r.Agg = v.Name
			case Duration:
				if v.Value < time.Millisecond {
					return fmt.Errorf("rollup interval must be at least 1ms")
				}
				r.Interval = v.Value
			default:
				return fmt.Errorf("rollup takes an aggregation and an interval such as 100ms")
			}
		}
	case "fill":
		if len(args) != 1 {
			return fmt.Errorf("fill takes one of %s", strings.Join(FillModes, ", "))
		}
		mode := ""
		switch v := args[0].(type) {
		case *Ref:
			mode = v.Name
		case String:
			mode = v.Value
		case Number:
			if v.Value == 0 {
				mode = "zero"
			}
		}
		if !slices.Contains(FillModes, mode) {
			return fmt.Errorf("fill takes one of %s", strings.Join(FillModes, ", "))
		}
		r.Fill = mode
	}
	return nil
}

// Refs lists every signal reference in n, in order.
func Refs(n Node) []*Ref {
	var out []*Ref
	walk(n, func(n Node) {
		if r, ok := n.(*Ref); ok {
			out = append(out, r)
		}
	})
	return out
}

// Vars lists the other queries n reads.
func Vars(n Node) []string {
	var out []string
	walk(n, func(n Node) {
		if v, ok := n.(Var); ok && !slices.Contains(out, v.Name) {
			out = append(out, v.Name)
		}
	})
	return out
}

func walk(n Node, fn func(Node)) {
	fn(n)
	switch v := n.(type) {
	case Unary:
		walk(v.X, fn)
	case Binary:
		walk(v.L, fn)
		walk(v.R, fn)
	case Call:
		for _, a := range v.Args {
			walk(a, fn)
		}
	}
}

// key groups refs that read the same rows: same signal, same filters.
func (r *Ref) key() string {
	return r.Name + filterKey(r.Filters)
}

func filterKey(fs []Filter) string {
	if len(fs) == 0 {
		return ""
	}
	parts := make([]string, len(fs))
	for i, f := range fs {
		neg := ""
		if f.Negate {
			neg = "!"
		}
		parts[i] = neg + f.Key + ":" + f.Value
	}
	slices.Sort(parts)
	return "{" + strings.Join(parts, ",") + "}"
}
