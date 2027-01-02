package sim

import (
	"flag"
	"fmt"
	"io"
	"time"
)

// Options describes a live stream or a set of daily practice runs.
type Options struct {
	progress    func(int)
	Days        int
	Duration    time.Duration
	Offset      time.Duration
	Hz          int
	Scenario    string
	preview     bool
	fixture     time.Time
	check, json bool
	rotate, e2e bool
}

func ParseOptions(args []string, output io.Writer) (Options, error) {
	var o Options
	f := flag.NewFlagSet("simulator", flag.ContinueOnError)
	f.SetOutput(output)
	f.Func("fixture", "emit an offline ingest JSON body starting at the given RFC3339 timestamp", func(value string) error {
		start, err := time.Parse(time.RFC3339Nano, value)
		if err != nil || start.UTC().Year() < 2000 || start.UTC().Year() > 2299 || start.Nanosecond()%1000 != 0 {
			return fmt.Errorf("use an RFC3339 timestamp from 2000 to 2299 with at most microsecond precision")
		}
		o.fixture = start.UTC()
		return nil
	})
	f.BoolVar(&o.check, "check", false, "run the HTTP, SQL, metrics and MQTT integration checks")
	f.BoolVar(&o.json, "json", false, "print the integration report as JSON (requires -check)")
	f.IntVar(&o.Days, "history", 0, "upload 1–7 daily practice runs instead of streaming live")
	f.DurationVar(&o.Offset, "offset", 0, "move historical runs earlier by this duration (up to 23h)")
	f.DurationVar(&o.Duration, "duration", 0, "live streaming limit (default continuous) or length of each historical run (default 10m)")
	f.IntVar(&o.Hz, "hz", 10, "samples per second (1, 2, 5, 10, 20, 25 or 50)")
	f.StringVar(&o.Scenario, "scenario", "practice", "practice or query (repeatable laps with sensor faults)")
	f.BoolVar(&o.preview, "preview", false, "summarize one run offline without creating a device or sending data")
	f.BoolVar(&o.rotate, "rotate-key", false, "replace the dedicated simulator key if the local copy is lost")
	f.BoolVar(&o.e2e, "e2e", false, "use the local end-to-end test stack instead of the development stack")
	if err := f.Parse(args); err != nil {
		return o, err
	}
	if f.NArg() != 0 {
		return o, fmt.Errorf("unexpected argument %q", f.Arg(0))
	}
	if o.json && !o.check {
		return o, fmt.Errorf("-json requires -check")
	}
	if o.check {
		var err error
		f.Visit(func(flag *flag.Flag) {
			switch flag.Name {
			case "check", "json", "e2e", "rotate-key":
			default:
				err = fmt.Errorf("-check uses a fixed fixture and cannot be combined with -%s", flag.Name)
			}
		})
		if err != nil {
			return o, err
		}
	}
	if o.Days > 0 && o.Duration == 0 {
		o.Duration = 10 * time.Minute
	}
	if (o.preview || !o.fixture.IsZero()) && o.Duration == 0 {
		o.Duration = queryLap
	}
	return o, o.Validate()
}

func (o Options) Validate() error {
	if o.Scenario != "practice" && o.Scenario != "query" {
		return fmt.Errorf("-scenario must be practice or query")
	}
	if !o.fixture.IsZero() {
		if o.preview || o.rotate || o.e2e || o.Days != 0 || o.Offset != 0 {
			return fmt.Errorf("-fixture only accepts -scenario, -hz and -duration")
		}
		if o.Duration <= 0 || o.Duration > 20*time.Minute {
			return fmt.Errorf("fixture duration must be positive and at most 20m")
		}
	}
	if o.preview && o.rotate {
		return fmt.Errorf("-preview cannot rotate a device key")
	}
	switch o.Hz {
	case 1, 2, 5, 10, 20, 25, 50:
	default:
		return fmt.Errorf("-hz must be 1, 2, 5, 10, 20, 25 or 50")
	}
	if o.Days < 0 || o.Days > 7 {
		return fmt.Errorf("-history must be between 1 and 7 days, or 0 for live mode")
	}
	if o.Offset < 0 || o.Offset > 23*time.Hour || (o.Offset != 0 && o.Days == 0) {
		return fmt.Errorf("-offset requires -history and must be between 0 and 23h")
	}
	if o.Days > 0 {
		if o.Duration < time.Minute || o.Duration > 20*time.Minute {
			return fmt.Errorf("historical -duration must be between 1m and 20m")
		}
	} else if o.Duration != 0 && o.Duration < o.period() {
		return fmt.Errorf("live -duration must be at least %s at %d Hz", o.period(), o.Hz)
	}
	if o.preview {
		if o.Duration > 20*time.Minute {
			return fmt.Errorf("preview duration cannot exceed 20m")
		}
	}
	return nil
}

func (o Options) period() time.Duration { return time.Second / time.Duration(o.Hz) }
