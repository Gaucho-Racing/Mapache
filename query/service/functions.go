package service

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

// Param kinds: s a series (any expression), n a constant number, w a window
// as a bucket count or a duration, m a mode word, v any number of series.
type function struct {
	Params    string `json:"params"`
	Optional  int    `json:"optional"`
	Signature string `json:"signature"`
	Doc       string `json:"doc"`
	eval      func(g grid, a []arg) []float64
}

type arg struct {
	s   []float64
	n   float64
	d   time.Duration
	str string
}

type grid struct {
	n    int
	step time.Duration
}

func (g grid) buckets(a arg) int {
	if a.d > 0 {
		return max(1, int(math.Round(float64(a.d)/float64(g.step))))
	}
	return max(1, int(a.n))
}

func (f function) check(args []Node) error {
	if strings.HasSuffix(f.Params, "v") {
		if len(args) < len(f.Params)-1 {
			return fmt.Errorf("takes at least %d arguments", len(f.Params)-1)
		}
		return nil
	}
	if len(args) < len(f.Params)-f.Optional || len(args) > len(f.Params) {
		return fmt.Errorf("expected %s", f.Signature)
	}
	for i, a := range args {
		switch f.Params[i] {
		case 'n':
			if _, ok := a.(Number); !ok {
				return fmt.Errorf("argument %d must be a number; expected %s", i+1, f.Signature)
			}
		case 'w':
			_, num := a.(Number)
			_, dur := a.(Duration)
			if !num && !dur {
				return fmt.Errorf("argument %d must be a bucket count or a duration such as 10s", i+1)
			}
		case 'm':
			if modeOf(a) == "" {
				return fmt.Errorf("argument %d must be a mode; expected %s", i+1, f.Signature)
			}
		}
	}
	return nil
}

func modeOf(n Node) string {
	switch v := n.(type) {
	case *Ref:
		if len(v.Filters) == 0 && !strings.Contains(v.Name, ".") {
			return v.Name
		}
	case String:
		return v.Value
	}
	return ""
}

func unaryMath(f func(float64) float64) func(grid, []arg) []float64 {
	return func(g grid, a []arg) []float64 {
		out := make([]float64, g.n)
		for i, v := range a[0].s {
			out[i] = f(v)
		}
		return out
	}
}

var functions = map[string]function{
	"abs":   {Params: "s", Signature: "abs(x)", Doc: "Absolute value.", eval: unaryMath(math.Abs)},
	"ceil":  {Params: "s", Signature: "ceil(x)", Doc: "Round up.", eval: unaryMath(math.Ceil)},
	"floor": {Params: "s", Signature: "floor(x)", Doc: "Round down.", eval: unaryMath(math.Floor)},
	"sqrt":  {Params: "s", Signature: "sqrt(x)", Doc: "Square root.", eval: unaryMath(math.Sqrt)},
	"exp":   {Params: "s", Signature: "exp(x)", Doc: "e to the power of x.", eval: unaryMath(math.Exp)},
	"ln":    {Params: "s", Signature: "ln(x)", Doc: "Natural logarithm.", eval: unaryMath(math.Log)},
	"log10": {Params: "s", Signature: "log10(x)", Doc: "Base 10 logarithm.", eval: unaryMath(math.Log10)},
	"log2":  {Params: "s", Signature: "log2(x)", Doc: "Base 2 logarithm.", eval: unaryMath(math.Log2)},
	"round": {Params: "sn", Optional: 1, Signature: "round(x, digits?)", Doc: "Round to a number of decimal places.",
		eval: func(g grid, a []arg) []float64 {
			scale := 1.0
			if len(a) > 1 {
				scale = math.Pow(10, a[1].n)
			}
			return unaryMath(func(v float64) float64 { return math.Round(v*scale) / scale })(g, a)
		}},
	"pow": {Params: "ss", Signature: "pow(x, y)", Doc: "x to the power of y.",
		eval: func(g grid, a []arg) []float64 { return zip(g, a[0].s, a[1].s, math.Pow) }},
	"clamp": {Params: "sss", Signature: "clamp(x, lo, hi)", Doc: "Limit x to the range [lo, hi].",
		eval: func(g grid, a []arg) []float64 {
			out := make([]float64, g.n)
			for i := range out {
				out[i] = math.Min(math.Max(a[0].s[i], a[1].s[i]), a[2].s[i])
			}
			return out
		}},
	"clamp_min": {Params: "ss", Signature: "clamp_min(x, lo)", Doc: "Raise values below lo to lo.",
		eval: func(g grid, a []arg) []float64 { return zip(g, a[0].s, a[1].s, math.Max) }},
	"clamp_max": {Params: "ss", Signature: "clamp_max(x, hi)", Doc: "Lower values above hi to hi.",
		eval: func(g grid, a []arg) []float64 { return zip(g, a[0].s, a[1].s, math.Min) }},
	"min": {Params: "sv", Signature: "min(a, b, ...)", Doc: "Smallest of several series, bucket by bucket.",
		eval: func(g grid, a []arg) []float64 { return fold(g, a, math.Min) }},
	"max": {Params: "sv", Signature: "max(a, b, ...)", Doc: "Largest of several series, bucket by bucket.",
		eval: func(g grid, a []arg) []float64 { return fold(g, a, math.Max) }},
	"if": {Params: "sss", Signature: "if(cond, then, else)", Doc: "then where cond is non-zero, else elsewhere.",
		eval: func(g grid, a []arg) []float64 {
			out := make([]float64, g.n)
			for i := range out {
				switch c := a[0].s[i]; {
				case math.IsNaN(c):
					out[i] = math.NaN()
				case c != 0:
					out[i] = a[1].s[i]
				default:
					out[i] = a[2].s[i]
				}
			}
			return out
		}},
	"default": {Params: "ss", Signature: "default(x, value)", Doc: "Replace empty buckets with value.",
		eval: func(g grid, a []arg) []float64 {
			out := slices.Clone(a[0].s)
			for i, v := range out {
				if math.IsNaN(v) {
					out[i] = a[1].s[i]
				}
			}
			return out
		}},
	"fill": {Params: "sm", Signature: "fill(x, null|zero|last|linear)", Doc: "Fill empty buckets.",
		eval: func(g grid, a []arg) []float64 { return fill(slices.Clone(a[0].s), a[1].str) }},
	"derivative": {Params: "s", Signature: "derivative(x)", Doc: "Change per second between buckets.",
		eval: func(g grid, a []arg) []float64 { return derivative(g, a[0].s) }},
	"rate": {Params: "s", Signature: "rate(x)", Doc: "Change per second of a counter; resets count from zero.",
		eval: func(g grid, a []arg) []float64 {
			out := derivative(g, a[0].s)
			for i, v := range out {
				if v < 0 {
					out[i] = a[0].s[i] / g.step.Seconds()
				}
			}
			return out
		}},
	"diff": {Params: "s", Signature: "diff(x)", Doc: "Change from the previous non-empty bucket.",
		eval: func(g grid, a []arg) []float64 {
			out := make([]float64, g.n)
			prev := math.NaN()
			for i, v := range a[0].s {
				out[i] = v - prev
				if !math.IsNaN(v) {
					prev = v
				}
			}
			return out
		}},
	"integral": {Params: "s", Signature: "integral(x)", Doc: "Running total of x times seconds, such as energy from power.",
		eval: func(g grid, a []arg) []float64 {
			out := make([]float64, g.n)
			sum, dt := 0.0, g.step.Seconds()
			for i, v := range a[0].s {
				if !math.IsNaN(v) {
					sum += v * dt
				}
				out[i] = sum
			}
			return out
		}},
	"cumsum": {Params: "s", Signature: "cumsum(x)", Doc: "Running total of x.",
		eval: func(g grid, a []arg) []float64 {
			out := make([]float64, g.n)
			sum := 0.0
			for i, v := range a[0].s {
				if !math.IsNaN(v) {
					sum += v
				}
				out[i] = sum
			}
			return out
		}},
	"moving_avg": {Params: "sw", Signature: "moving_avg(x, window)", Doc: "Average over the trailing window (buckets or a duration).",
		eval: func(g grid, a []arg) []float64 {
			return moving(g, a, func(vs []float64) float64 { return sum(vs) / float64(len(vs)) })
		}},
	"moving_sum": {Params: "sw", Signature: "moving_sum(x, window)", Doc: "Sum over the trailing window.",
		eval: func(g grid, a []arg) []float64 { return moving(g, a, sum) }},
	"moving_min": {Params: "sw", Signature: "moving_min(x, window)", Doc: "Minimum over the trailing window.",
		eval: func(g grid, a []arg) []float64 {
			return moving(g, a, func(vs []float64) float64 { return slices.Min(vs) })
		}},
	"moving_max": {Params: "sw", Signature: "moving_max(x, window)", Doc: "Maximum over the trailing window.",
		eval: func(g grid, a []arg) []float64 {
			return moving(g, a, func(vs []float64) float64 { return slices.Max(vs) })
		}},
	"moving_median": {Params: "sw", Signature: "moving_median(x, window)", Doc: "Median over the trailing window, which ignores spikes.",
		eval: func(g grid, a []arg) []float64 {
			return moving(g, a, func(vs []float64) float64 { return quantile(vs, 0.5) })
		}},
	"ewma": {Params: "sw", Signature: "ewma(x, span)", Doc: "Exponentially weighted moving average over a span of buckets or a duration.",
		eval: func(g grid, a []arg) []float64 {
			alpha := 2 / (float64(g.buckets(a[1])) + 1)
			out := make([]float64, g.n)
			avg := math.NaN()
			for i, v := range a[0].s {
				switch {
				case math.IsNaN(v):
				case math.IsNaN(avg):
					avg = v
				default:
					avg += alpha * (v - avg)
				}
				out[i] = avg
			}
			return out
		}},
	"zscore": {Params: "sw", Signature: "zscore(x, window)", Doc: "Standard deviations from the trailing window's mean, for anomalies.",
		eval: func(g grid, a []arg) []float64 {
			mean := moving(g, a, func(vs []float64) float64 { return sum(vs) / float64(len(vs)) })
			sd := moving(g, a, stddev)
			out := make([]float64, g.n)
			for i, v := range a[0].s {
				out[i] = (v - mean[i]) / sd[i]
				if sd[i] == 0 {
					out[i] = 0
				}
			}
			return out
		}},
}

// Catalog lists the functions for editors and autocompletion.
func Catalog() []function {
	names := make([]string, 0, len(functions))
	for n := range functions {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]function, len(names))
	for i, n := range names {
		out[i] = functions[n]
	}
	return out
}

func zip(g grid, x, y []float64, f func(a, b float64) float64) []float64 {
	out := make([]float64, g.n)
	for i := range out {
		out[i] = f(x[i], y[i])
	}
	return out
}

func fold(g grid, a []arg, f func(a, b float64) float64) []float64 {
	out := slices.Clone(a[0].s)
	for _, s := range a[1:] {
		for i, v := range s.s {
			switch {
			case math.IsNaN(out[i]):
				out[i] = v
			case !math.IsNaN(v):
				out[i] = f(out[i], v)
			}
		}
	}
	return out
}

func derivative(g grid, s []float64) []float64 {
	out := make([]float64, g.n)
	prev, prevAt := math.NaN(), 0
	for i, v := range s {
		out[i] = math.NaN()
		if math.IsNaN(v) {
			continue
		}
		if !math.IsNaN(prev) {
			out[i] = (v - prev) / (float64(i-prevAt) * g.step.Seconds())
		}
		prev, prevAt = v, i
	}
	return out
}

func moving(g grid, a []arg, f func([]float64) float64) []float64 {
	w := g.buckets(a[1])
	out := make([]float64, g.n)
	window := make([]float64, 0, w)
	for i := range out {
		window = window[:0]
		for j := max(0, i-w+1); j <= i; j++ {
			if v := a[0].s[j]; !math.IsNaN(v) {
				window = append(window, v)
			}
		}
		if len(window) == 0 {
			out[i] = math.NaN()
			continue
		}
		out[i] = f(window)
	}
	return out
}

func fill(s []float64, mode string) []float64 {
	switch mode {
	case "zero":
		for i, v := range s {
			if math.IsNaN(v) {
				s[i] = 0
			}
		}
	case "last":
		last := math.NaN()
		for i, v := range s {
			if math.IsNaN(v) {
				s[i] = last
			} else {
				last = v
			}
		}
	case "linear":
		prev := -1
		for i, v := range s {
			if math.IsNaN(v) {
				continue
			}
			if prev >= 0 && i-prev > 1 {
				for j := prev + 1; j < i; j++ {
					s[j] = s[prev] + (v-s[prev])*float64(j-prev)/float64(i-prev)
				}
			}
			prev = i
		}
	}
	return s
}

func sum(vs []float64) float64 {
	t := 0.0
	for _, v := range vs {
		t += v
	}
	return t
}

func stddev(vs []float64) float64 {
	if len(vs) == 0 {
		return math.NaN()
	}
	mean := sum(vs) / float64(len(vs))
	sq := 0.0
	for _, v := range vs {
		sq += (v - mean) * (v - mean)
	}
	return math.Sqrt(sq / float64(len(vs)))
}

// quantile sorts vs in place and interpolates between the nearest ranks,
// matching ClickHouse's quantileExact closely enough for charts.
func quantile(vs []float64, q float64) float64 {
	if len(vs) == 0 {
		return math.NaN()
	}
	slices.Sort(vs)
	pos := q * float64(len(vs)-1)
	lo := int(math.Floor(pos))
	hi := min(lo+1, len(vs)-1)
	return vs[lo] + (vs[hi]-vs[lo])*(pos-float64(lo))
}
