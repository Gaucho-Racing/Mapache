package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// RunAdmin uses a separate logger, so running the admin in a container never
// requires a mount of the developer's CLI credentials.
func RunAdmin(ctx context.Context, o Options, compose bool, progress func(int)) error {
	o.progress = progress
	return run(ctx, o, compose, adminDeviceName, "admin-")
}

func Run(ctx context.Context, o Options) error {
	if o.check {
		report := runChecks(ctx, false, o.e2e, o.rotate, deviceName, "")
		if err := report.write(os.Stdout, o.json); err != nil {
			return err
		}
		if !report.Passed {
			return fmt.Errorf("integration checks failed")
		}
		return nil
	}
	return run(ctx, o, false, deviceName, "")
}

func run(ctx context.Context, o Options, compose bool, logger, prefix string) error {
	if err := o.Validate(); err != nil {
		return err
	}
	if !o.fixture.IsZero() {
		b, err := o.generate(ctx, o.fixture)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(b)
	}
	// Keep a gap before live driving so session detection can separate it.
	end := time.Now().UTC().Add(-11 * time.Minute).Truncate(30 * time.Minute).Add(-o.Offset)
	if o.preview {
		return preview(ctx, os.Stdout, end, o)
	}
	local, err := localStack(compose, o.e2e, prefix)
	if err != nil {
		return err
	}
	t := target{vehicleSlug, "GR26 Simulator", logger, local.keyFile, o.rotate}
	var key string
	err = provision(ctx, local.base, t, func(c connection) error { key = c.key; return nil })
	if err != nil {
		return err
	}
	port, broker, base := local.port, local.broker, local.base
	if o.Days == 0 {
		if o.progress == nil {
			fmt.Println("Live queries:", o.queryURL(port))
		}
		return stream(ctx, broker, key, o)
	}
	if err := history(ctx, gateway{base: base, token: key}, end, o); err != nil {
		return err
	}
	if o.progress == nil {
		fmt.Println("Historical queries:", o.queryURL(port))
	}
	return nil
}

type stack struct {
	base, broker, keyFile string
	port                  int
}

func localStack(compose, e2e bool, prefix string) (stack, error) {
	// Keep the simulator off staging and production, including when the
	// developer's shell contains deployment URLs or API keys.
	port, broker := 10310, "127.0.0.1:1883"
	if e2e {
		port, broker = 20310, "127.0.0.1:11883"
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return stack{}, err
	}
	keyFile := filepath.Join(dir, "mapache-simulator", fmt.Sprintf("%s%d.key", prefix, port))
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	if compose {
		base, broker = "http://kerbecs:10310", "emqx:1883"
	}
	return stack{base, broker, keyFile, port}, nil
}

func (o Options) queryURL(port int) string {
	return fmt.Sprintf("http://localhost:%d", port) + o.QueryPath()
}

func (o Options) QueryPath() string {
	params := url.Values{}
	if o.Days == 0 {
		params.Set("live", "true")
		params.Set("range", "1m")
	} else {
		// Include the newest run while keeping the plot under 20,000 buckets.
		switch age := 41*time.Minute + o.Offset + o.Duration; {
		case age <= time.Hour:
			params.Set("range", "1h")
			params.Set("interval", "1s")
		case age <= 6*time.Hour:
			params.Set("range", "6h")
			params.Set("interval", "5s")
		case age <= 24*time.Hour:
			params.Set("range", "24h")
			params.Set("interval", "10s")
		default:
			params.Set("range", "7d")
			params.Set("interval", "1m")
		}
	}
	queries := `[{"name":"speed","expr":"mapache.speed * 3.6"},{"name":"throttle","expr":"vdm.throttle"},{"name":"brake","expr":"vdm.brake"}]`
	if o.Scenario == "query" {
		queries = `[{"name":"reference","expr":"phone.gps.speed"},{"name":"sensor","expr":"sim.speed"},{"name":"peak","expr":"max:sim.pack_current"},{"name":"temperature","expr":"sim.motor_temp"}]`
		if o.Days == 0 {
			switch {
			case o.Hz >= 10:
				params.Set("interval", "100ms")
			case o.Hz >= 5:
				params.Set("interval", "250ms")
			default:
				params.Set("interval", "1s")
			}
		}
	}
	params.Set("queries", queries)
	return fmt.Sprintf("/%s/%s/queries?%s", orgSlug, vehicleSlug, params.Encode())
}

func history(ctx context.Context, g gateway, end time.Time, o Options) error {
	for day := o.Days - 1; day >= 0; day-- {
		start := end.AddDate(0, 0, -day).Add(-o.Duration)
		b, err := o.generate(ctx, start)
		if err != nil {
			return err
		}
		result, err := g.upload(ctx, b)
		if err != nil {
			return err
		}
		if o.progress != nil {
			o.progress(result.Accepted)
			continue
		}
		fmt.Printf("%s  %s %s at %d Hz, %d readings accepted\n", start.Format(time.RFC3339), o.Duration, o.Scenario, o.Hz, result.Accepted)
	}
	return nil
}

type receipt struct {
	ID                 string `json:"upload_id"`
	Accepted, Rejected int
	Errors             []struct {
		Index int
		Error string
	}
}

func (g gateway) upload(ctx context.Context, b batch) (receipt, error) {
	var result receipt
	if err := g.call(ctx, "POST", "/ingest/signals", b, &result); err != nil {
		return result, err
	}
	if result.Rejected != 0 || result.Accepted != len(b.Signals) {
		return result, fmt.Errorf("ingest accepted %d/%d readings, rejected %d: %v", result.Accepted, len(b.Signals), result.Rejected, result.Errors)
	}
	return result, nil
}
