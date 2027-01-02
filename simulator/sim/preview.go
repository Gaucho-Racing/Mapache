package sim

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"time"
)

// Generate one run using the same sample grid as the live logger.
func (o Options) generate(ctx context.Context, start time.Time) (batch, error) {
	d := o.drive(start)
	channels := 11
	if d.query {
		channels += 4
	}
	n := (o.Duration + d.period - 1) / d.period
	b := batch{Signals: make([]reading, 0, int(n)*channels)}
	for t := time.Duration(0); t < o.Duration; t += d.period {
		if err := ctx.Err(); err != nil {
			return batch{}, err
		}
		b.sample(start.Add(t), t, d)
	}
	return b, nil
}

func preview(ctx context.Context, out io.Writer, end time.Time, o Options) error {
	start := end.Add(-o.Duration)
	b, err := o.generate(ctx, start)
	if err != nil {
		return err
	}
	type stats struct {
		n         int
		min, max  float64
		last, gap int64
	}
	channels := make(map[string]stats)
	for _, r := range b.Signals {
		s := channels[r.Name]
		if s.n == 0 {
			s.min, s.max = r.Value, r.Value
		} else {
			s.gap = max(s.gap, r.TS-s.last)
			s.min = min(s.min, r.Value)
			s.max = max(s.max, r.Value)
		}
		s.n++
		s.last = r.TS
		channels[r.Name] = s
	}
	fmt.Fprintf(out, "Offline preview of one %s run · %s at %d Hz · %d readings\n", o.Scenario, o.Duration, o.Hz, len(b.Signals))
	fmt.Fprintf(out, "%-22s %8s %12s %12s %12s\n", "Signal", "Readings", "Min", "Max", "Max spacing")
	for _, name := range slices.Sorted(maps.Keys(channels)) {
		s := channels[name]
		spacing := "-"
		if s.n > 1 {
			spacing = (time.Duration(s.gap) * time.Microsecond).String()
		}
		fmt.Fprintf(out, "%-22s %8d %12.3f %12.3f %12s\n", name, s.n, s.min, s.max, spacing)
	}
	return nil
}
