package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/gaucho-racing/mapache/query/config"
)

// Query is one named expression of a request. Hidden queries are computed
// for others to read through $name but not returned.
type Query struct {
	Name   string `json:"name"`
	Expr   string `json:"expr"`
	Hidden bool   `json:"hidden"`
}

// ValidationError is a request the caller can fix.
type ValidationError struct {
	Query   string `json:"query,omitempty"`
	Pos     *int   `json:"pos,omitempty"`
	Message string `json:"message"`
}

func (e *ValidationError) Error() string {
	if e.Query != "" {
		return e.Query + ": " + e.Message
	}
	return e.Message
}

func invalid(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

var queryName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

type compiledQuery struct {
	Query
	node Node
}

// Plan is a request's queries parsed, ordered so every query comes after
// the ones it reads, with the signal reads they share.
type Plan struct {
	queries []compiledQuery
	refs    []*Ref
	// floor is the widest interval any ref asks for.
	floor time.Duration
}

func Compile(queries []Query) (*Plan, error) {
	if len(queries) == 0 || len(queries) > 16 {
		return nil, invalid("send 1 to 16 queries")
	}
	byName := map[string]compiledQuery{}
	var order []string
	for _, q := range queries {
		if !queryName.MatchString(q.Name) {
			return nil, &ValidationError{Query: q.Name, Message: "query names are lowercase letters, digits and underscores, starting with a letter"}
		}
		if _, dup := byName[q.Name]; dup {
			return nil, &ValidationError{Query: q.Name, Message: "two queries share this name"}
		}
		n, err := Parse(q.Expr)
		if err != nil {
			var pe *ParseError
			if errors.As(err, &pe) {
				return nil, &ValidationError{Query: q.Name, Pos: &pe.Pos, Message: pe.Message}
			}
			return nil, &ValidationError{Query: q.Name, Message: err.Error()}
		}
		byName[q.Name] = compiledQuery{Query: q, node: n}
		order = append(order, q.Name)
	}

	p := &Plan{}
	state := map[string]int{}
	var visit func(name, from string) error
	visit = func(name, from string) error {
		q, ok := byName[name]
		if !ok {
			return &ValidationError{Query: from, Message: "there is no query named $" + name}
		}
		switch state[name] {
		case 1:
			return &ValidationError{Query: from, Message: "queries read each other in a cycle through $" + name}
		case 2:
			return nil
		}
		state[name] = 1
		for _, v := range Vars(q.node) {
			if err := visit(v, name); err != nil {
				return err
			}
		}
		state[name] = 2
		p.queries = append(p.queries, q)
		return nil
	}
	for _, name := range order {
		if err := visit(name, name); err != nil {
			return nil, err
		}
	}

	seen := map[string]bool{}
	for _, q := range p.queries {
		for _, r := range Refs(q.node) {
			p.floor = max(p.floor, r.Interval)
			if k := r.key() + "|" + r.Agg; !seen[k] {
				seen[k] = true
				p.refs = append(p.refs, r)
			}
		}
	}
	if len(p.refs) > config.MaxRefs {
		return nil, invalid("queries read %d signals; the limit is %d", len(p.refs), config.MaxRefs)
	}
	return p, nil
}

// Names are the signals a plan reads, without duplicates.
func (p *Plan) Names() []string {
	var out []string
	for _, r := range p.refs {
		if !slices.Contains(out, r.Name) {
			out = append(out, r.Name)
		}
	}
	return out
}

// Grid is the buckets a query is evaluated on: n buckets of step, the first
// starting at unix microsecond start*step. Buckets are aligned to the epoch
// so live and stored reads agree on boundaries.
type Grid struct {
	Start int64
	N     int
	Step  time.Duration
}

func (g Grid) stepUS() int64 { return g.Step.Microseconds() }

func (g Grid) StartTime() time.Time { return time.UnixMicro(g.Start * g.stepUS()).UTC() }

func (g Grid) EndTime() time.Time { return time.UnixMicro((g.Start + int64(g.N)) * g.stepUS()).UTC() }

var niceSteps = []time.Duration{
	time.Millisecond, 2 * time.Millisecond, 5 * time.Millisecond, 10 * time.Millisecond, 20 * time.Millisecond,
	50 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond, 500 * time.Millisecond,
	time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second, 15 * time.Second, 30 * time.Second,
	time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 30 * time.Minute,
	time.Hour, 2 * time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour,
}

// Step picks the bucket width: interval when given, else a round width that
// gives about points buckets, never finer than any ref's rollup.
func (p *Plan) Step(span, interval time.Duration, points int) (time.Duration, error) {
	if points <= 0 {
		points = config.DefaultPoints
	}
	step := interval
	if step == 0 {
		rough := span / time.Duration(min(points, config.MaxPoints))
		step = niceSteps[len(niceSteps)-1]
		for _, s := range niceSteps {
			if s >= rough {
				step = s
				break
			}
		}
	}
	step = max(step, p.floor, time.Millisecond).Truncate(time.Millisecond)
	if n := span / step; n > config.MaxPoints {
		return 0, invalid("that range holds %d buckets of %s; the limit is %d, so use a wider interval", n, step, config.MaxPoints)
	}
	return step, nil
}

func GridFor(from, to time.Time, step time.Duration) Grid {
	us := step.Microseconds()
	start := floorDiv(from.UnixMicro(), us)
	end := ceilDiv(to.UnixMicro(), us)
	return Grid{Start: start, N: int(max(1, end-start)), Step: step}
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func ceilDiv(a, b int64) int64 { return -floorDiv(-a, b) }

// Lookup returns a ref's value in each bucket of the grid, NaN where empty.
type Lookup func(r *Ref) []float64

// Evaluate runs every query of the plan over one grid.
func (p *Plan) Evaluate(g Grid, lookup Lookup) (map[string][]float64, error) {
	e := &evaluator{g: grid{n: g.N, step: g.Step}, lookup: lookup, results: map[string][]float64{}}
	for _, q := range p.queries {
		v, err := e.eval(q.node)
		if err != nil {
			return nil, &ValidationError{Query: q.Name, Message: err.Error()}
		}
		e.results[q.Name] = v
	}
	return e.results, nil
}

// Visible are the queries a response returns, in the order they were sent.
func (p *Plan) Visible(sent []Query) []Query {
	var out []Query
	for _, q := range sent {
		if !q.Hidden {
			out = append(out, q)
		}
	}
	return out
}

type evaluator struct {
	g       grid
	lookup  Lookup
	results map[string][]float64
}

func (e *evaluator) constant(v float64) []float64 {
	out := make([]float64, e.g.n)
	for i := range out {
		out[i] = v
	}
	return out
}

func (e *evaluator) eval(n Node) ([]float64, error) {
	switch v := n.(type) {
	case Number:
		return e.constant(v.Value), nil
	case Duration:
		return nil, fmt.Errorf("a duration such as %s only makes sense as a function argument", v.Value)
	case String:
		return nil, fmt.Errorf("text such as %q only makes sense as a function argument", v.Value)
	case Var:
		return e.results[v.Name], nil
	case *Ref:
		values := e.lookup(v)
		if v.Fill != "" {
			values = fill(slices.Clone(values), v.Fill)
		}
		return values, nil
	case Unary:
		x, err := e.eval(v.X)
		if err != nil {
			return nil, err
		}
		out := make([]float64, e.g.n)
		for i, a := range x {
			switch {
			case v.Op == "-":
				out[i] = -a
			case math.IsNaN(a):
				out[i] = a
			default:
				out[i] = boolean(a == 0)
			}
		}
		return out, nil
	case Binary:
		l, err := e.eval(v.L)
		if err != nil {
			return nil, err
		}
		r, err := e.eval(v.R)
		if err != nil {
			return nil, err
		}
		return zip(e.g, l, r, binaryOp(v.Op)), nil
	case Call:
		f := functions[v.Fn]
		args := make([]arg, len(v.Args))
		for i, a := range v.Args {
			kind := byte('s')
			if i < len(f.Params) {
				kind = f.Params[i]
			}
			switch kind {
			case 'n':
				args[i].n = a.(Number).Value
			case 'w':
				if d, ok := a.(Duration); ok {
					args[i].d = d.Value
				} else {
					args[i].n = a.(Number).Value
				}
			case 'm':
				args[i].str = modeOf(a)
				if v.Fn == "fill" && !slices.Contains(FillModes, args[i].str) {
					return nil, fmt.Errorf("fill takes one of null, zero, last, linear")
				}
			default:
				s, err := e.eval(a)
				if err != nil {
					return nil, err
				}
				args[i].s = s
			}
		}
		return f.eval(e.g, args), nil
	}
	return nil, fmt.Errorf("cannot evaluate %T", n)
}

func boolean(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func binaryOp(op string) func(a, b float64) float64 {
	cmp := func(f func(a, b float64) bool) func(a, b float64) float64 {
		return func(a, b float64) float64 {
			if math.IsNaN(a) || math.IsNaN(b) {
				return math.NaN()
			}
			return boolean(f(a, b))
		}
	}
	switch op {
	case "+":
		return func(a, b float64) float64 { return a + b }
	case "-":
		return func(a, b float64) float64 { return a - b }
	case "*":
		return func(a, b float64) float64 { return a * b }
	case "/":
		return func(a, b float64) float64 { return a / b }
	case "%":
		return math.Mod
	case "==":
		return cmp(func(a, b float64) bool { return a == b })
	case "!=":
		return cmp(func(a, b float64) bool { return a != b })
	case "<":
		return cmp(func(a, b float64) bool { return a < b })
	case "<=":
		return cmp(func(a, b float64) bool { return a <= b })
	case ">":
		return cmp(func(a, b float64) bool { return a > b })
	case ">=":
		return cmp(func(a, b float64) bool { return a >= b })
	case "&&":
		return cmp(func(a, b float64) bool { return a != 0 && b != 0 })
	case "||":
		return cmp(func(a, b float64) bool { return a != 0 || b != 0 })
	}
	return func(a, b float64) float64 { return math.NaN() }
}

// Values encode NaN and infinities as null, which JSON has no other way to say.
type Values []float64

func (v Values) MarshalJSON() ([]byte, error) {
	buf := make([]byte, 0, len(v)*8+2)
	buf = append(buf, '[')
	for i, x := range v {
		if i > 0 {
			buf = append(buf, ',')
		}
		if math.IsNaN(x) || math.IsInf(x, 0) {
			buf = append(buf, "null"...)
			continue
		}
		buf = strconv.AppendFloat(buf, x, 'g', -1, 64)
	}
	return append(buf, ']'), nil
}

var _ json.Marshaler = Values(nil)
