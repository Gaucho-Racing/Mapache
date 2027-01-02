package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/url"
	"regexp"
	"time"
)

const checkSlug = "gr26-check"

// Report contains no credentials. Only checks that actually ran are included.
type Report struct {
	Passed   bool      `json:"passed"`
	Checks   []Check   `json:"checks"`
	UploadID string    `json:"upload_id,omitempty"`
	From     time.Time `json:"from,omitzero"`
	To       time.Time `json:"to,omitzero"`
	Readings int       `json:"readings"`
}

type Check struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

func (r *Report) record(name, success string, err error) {
	if err != nil {
		success = err.Error()
	}
	r.Checks = append(r.Checks, Check{name, err == nil, success})
}

func (r Report) write(w io.Writer, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(w).Encode(r)
	}
	for _, c := range r.Checks {
		label := "PASS"
		if !c.Passed {
			label = "FAIL"
		}
		if _, err := fmt.Fprintf(w, "%s  %s · %s\n", label, c.Name, c.Detail); err != nil {
			return err
		}
	}
	return nil
}

func CheckAdmin(ctx context.Context, compose bool) Report {
	return runChecks(ctx, compose, false, false, adminDeviceName, "admin-")
}

func runChecks(ctx context.Context, compose, e2e, rotate bool, logger, prefix string) Report {
	r := Report{}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	local, err := localStack(compose, e2e, prefix+"check-")
	if err == nil {
		dest := target{checkSlug, "GR26 Integration Checks", logger + " (checks)", local.keyFile, rotate}
		err = provision(ctx, local.base, dest, func(c connection) error {
			r = c.check(ctx, local.broker)
			return nil
		})
	}
	if err != nil {
		r.record("Set up test vehicle", "", err)
	}
	return r
}

// CheckE2E runs the same suite against the isolated local e2e stack using
// the test's own vehicle and credentials. No seed account or key files.
func CheckE2E(ctx context.Context, orgID, vehicleID, deviceID, token, key string) Report {
	c := connection{gateway{"http://127.0.0.1:20310", token}, orgID, vehicleID, deviceID, key}
	return c.check(ctx, "127.0.0.1:11883")
}

var safeID = regexp.MustCompile(`^[a-z]+_[a-zA-Z0-9]+$`)

func (c connection) check(ctx context.Context, broker string) Report {
	o := Options{Scenario: "query", Days: 1, Hz: 10, Duration: 2 * queryLap}
	// Keep both laps on whole-second boundaries. Scope every historical
	// assertion to this upload, including when an earlier run overlapped.
	end := time.Now().UTC().Truncate(time.Second).Add(-15 * time.Minute)
	r := Report{From: end.Add(-o.Duration), To: end}
	b, err := o.generate(ctx, r.From)
	var result receipt
	if err == nil {
		result, err = (gateway{c.owner.base, c.key}).upload(ctx, b)
		if err == nil && (!safeID.MatchString(result.ID) || result.Accepted != 18512) {
			err = fmt.Errorf("expected an upload ID and 18512 readings, got %q and %d", result.ID, result.Accepted)
		}
	}
	r.record("HTTP ingest", "18,512 readings accepted across two laps", err)
	if err == nil {
		r.UploadID = result.ID
		r.Readings = result.Accepted
		err = c.counts(ctx, r.From, r.To, "upload_id", r.UploadID, 1320)
		r.record("SQL read-back", "All 15 signals have the expected sample counts", err)
		r.metrics(ctx, c)
		r.record("One-second aggregation", "Each 150 A spike adds 15 A to the one-second average", r.rollup(ctx, c))
	}
	if ctx.Err() == nil {
		n, err := c.checkMQTT(ctx, broker)
		r.Readings += n
		r.record("MQTT delivery", "220 live readings retrieved through SQL", err)
	}
	if ctx.Err() != nil {
		r.record("Finish checks", "", ctx.Err())
	}
	r.Passed = true
	for _, check := range r.Checks {
		r.Passed = r.Passed && check.Passed
	}
	return r
}

func (c connection) query(ctx context.Context, endpoint string, body any, out any) error {
	return c.owner.call(ctx, "POST", "/query/orgs/"+url.PathEscape(c.orgID)+"/vehicles/"+url.PathEscape(c.vehicleID)+"/"+endpoint, body, out)
}

func (c connection) counts(ctx context.Context, from, to time.Time, column, id string, frames int) error {
	if !safeID.MatchString(id) {
		return fmt.Errorf("invalid %s", column)
	}
	stmt := "SELECT name, count() FROM readings WHERE " + column + " = '" + id + "' GROUP BY name ORDER BY name"
	var result struct {
		Rows      [][]any
		Truncated bool
	}
	if err := c.query(ctx, "sql", map[string]any{"from": from, "to": to, "sql": stmt, "resolution": "1s"}, &result); err != nil {
		return err
	}
	want := map[string]int{}
	for _, name := range []string{"phone.gps.latitude", "phone.gps.longitude", "phone.gps.altitude", "phone.gps.course", "phone.gps.speed", "vdm.throttle", "vdm.brake", "inverter.motor_rpm", "inverter.motor_temp", "bcu.pack_voltage", "bcu.pack_current"} {
		want[name] = frames
	}
	if column == "upload_id" {
		want["sim.lap"], want["sim.speed"], want["sim.motor_temp"], want["sim.pack_current"] = 1320, 1220, 132, 1320
	}
	if result.Truncated || len(result.Rows) != len(want) {
		return fmt.Errorf("expected %d signals, got %d", len(want), len(result.Rows))
	}
	for _, row := range result.Rows {
		if len(row) != 2 {
			return fmt.Errorf("expected signal and count")
		}
		name, _ := row[0].(string)
		n, ok := want[name]
		if !ok || row[1] != float64(n) {
			return fmt.Errorf("%s expected %d readings, got %v", name, n, row[1])
		}
		delete(want, name)
	}
	return nil
}

func (c connection) checkMQTT(ctx context.Context, broker string) (int, error) {
	var first time.Time
	n := 0
	o := Options{Hz: 10, Scenario: "practice", Duration: 2 * time.Second, progress: func(count int) { n += count }}
	if err := streamAt(ctx, broker, c.key, o, &first); err != nil {
		return n, err
	}
	// A QoS acknowledgement can precede storage. Retry only the read.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for {
		err := c.counts(ctx, first, first.Add(o.Duration), "device_id", c.deviceID, 20)
		if err == nil {
			return n, nil
		}
		select {
		case <-ctx.Done():
			return n, fmt.Errorf("waiting for MQTT readings: %w (%v)", ctx.Err(), err)
		case <-time.After(300 * time.Millisecond):
		}
	}
}

type metric struct {
	Name string `json:"name"`
	Expr string `json:"expr"`
}

func (r Report) queries() []metric {
	f := "{upload:" + r.UploadID + "}"
	return []metric{
		{"reference", "phone.gps.speed" + f}, {"sensor", "sim.speed" + f}, {"filled", "fill(sim.speed" + f + ", linear)"},
		{"peak", "max:sim.pack_current" + f}, {"current", "bcu.pack_current" + f}, {"temperature", "sim.motor_temp" + f}, {"lap", "sim.lap" + f},
	}
}

func (r Report) QueryPath() string {
	q, _ := json.Marshal(r.queries())
	params := url.Values{"queries": {string(q)}, "range": {"1h"}, "interval": {"1s"}}
	return "/" + orgSlug + "/" + checkSlug + "/queries?" + params.Encode()
}

type metricsResult struct {
	Start  int64 `json:"start_ms"`
	Step   int   `json:"step_ms"`
	Series []struct {
		Name   string
		Values []*float64
	}
}

func (r *Report) metrics(ctx context.Context, c connection) {
	var result metricsResult
	err := c.query(ctx, "metrics", map[string]any{"from": r.From, "to": r.To, "interval": "100ms", "queries": r.queries()}, &result)
	if err == nil {
		err = r.verify(result)
	}
	r.record("Metrics at 100 ms", "Two speed gaps, linear fill, 150 A spikes, 1 Hz temperature and lap counts", err)
}

// Compare a derived series at a coarser interval with its known change.
// Each spike affects one of the ten samples in its second.
func (r Report) rollup(ctx context.Context, c connection) error {
	f := "{upload:" + r.UploadID + "}"
	queries := []metric{{"delta", "sim.pack_current" + f + " - bcu.pack_current" + f}}
	var result metricsResult
	if err := c.query(ctx, "metrics", map[string]any{"from": r.From, "to": r.To, "interval": "1s", "queries": queries}, &result); err != nil {
		return err
	}
	if result.Start != r.From.UnixMilli() || result.Step != 1000 || len(result.Series) != 1 || result.Series[0].Name != "delta" || len(result.Series[0].Values) != 132 {
		return fmt.Errorf("expected 132 one-second averages from %s", r.From)
	}
	for i, v := range result.Series[0].Values {
		want := 0.0
		if i%66 == 35 {
			want = 15
		}
		if v == nil {
			return fmt.Errorf("missing average at %d s", i)
		}
		if math.Abs(*v-want) > 1e-6 {
			return fmt.Errorf("expected %g A above reference at %d s, got %g A", want, i, *v)
		}
	}
	return nil
}

func (r Report) verify(result metricsResult) error {
	if result.Start != r.From.UnixMilli() || result.Step != 100 {
		return fmt.Errorf("expected 100 ms buckets from %s, got %d ms from %d", r.From, result.Step, result.Start)
	}
	values := map[string][]*float64{}
	for _, s := range result.Series {
		values[s.Name] = s.Values
	}
	for _, q := range r.queries() {
		if len(values[q.Name]) != 1320 {
			return fmt.Errorf("%s expected 1320 buckets, got %d", q.Name, len(values[q.Name]))
		}
	}
	for i := range 1320 {
		phase := i % 660
		for _, name := range []string{"reference", "current", "peak", "filled", "lap"} {
			if values[name][i] == nil {
				return fmt.Errorf("%s missing at %d ms", name, i*100)
			}
		}
		if *values["lap"][i] != float64(1+i/660) {
			return fmt.Errorf("wrong lap at %d ms", i*100)
		}
		if (values["temperature"][i] != nil) != (i%10 == 0) {
			return fmt.Errorf("expected 1 Hz temperature at %d ms", i*100)
		}
		gap := phase >= 150 && phase < 200
		speed := *values["reference"][i]
		sensor := values["sensor"][i]
		if (sensor == nil) != gap || (!gap && math.Abs(*sensor-speed) > 1e-6) {
			return fmt.Errorf("speed dropout mismatch at %d ms", i*100)
		}
		if gap {
			lo, hi := values["reference"][i-phase+149], values["reference"][i-phase+200]
			if hi == nil {
				return fmt.Errorf("missing speed after gap at %d ms", i*100)
			}
			speed = *lo + (*hi-*lo)*float64(phase-149)/51
		}
		if math.Abs(*values["filled"][i]-speed) > 1e-6 {
			return fmt.Errorf("linear interpolation mismatch at %d ms", i*100)
		}
		want := 0.0
		if phase == 350 {
			want = 150
		}
		if delta := *values["peak"][i] - *values["current"][i]; math.Abs(delta-want) > 1e-6 {
			return fmt.Errorf("current spike at %d ms expected %g A above reference, got %g A", i*100, want, delta)
		}
	}
	return nil
}
