package sim

import (
	"bytes"
	"encoding/json"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCheckAndFixtureOptions(t *testing.T) {
	const at = "2026-10-13T12:00:00.123456Z"
	for _, args := range [][]string{
		{"-check", "-preview"}, {"-check", "-history", "1"}, {"-json"}, {"-check", "-hz", "20"},
		{"-fixture", "now"}, {"-fixture", at, "-history", "1"}, {"-fixture", at, "-rotate-key"},
		{"-fixture", at, "-duration", "1h"}, {"-fixture", at, "-check"},
	} {
		if _, err := ParseOptions(args, io.Discard); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	o, err := ParseOptions([]string{"-fixture", at, "-scenario", "query"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	b, err := o.generate(t.Context(), o.fixture)
	if err != nil || len(b.Signals) != 9256 || b.Signals[0].TS != 1791892800123456 {
		t.Fatalf("unexpected fixture: %d readings, %v", len(b.Signals), err)
	}
	o, err = ParseOptions([]string{"-check", "-json", "-e2e"}, io.Discard)
	if err != nil || !o.check || !o.json || !o.e2e {
		t.Fatal("check mode", err)
	}
}

func TestVerifyQueryRegression(t *testing.T) {
	report := Report{From: time.Unix(1000, 0), UploadID: "upl_fixture"}
	result := metricsResult{Start: report.From.UnixMilli(), Step: 100}
	values := map[string][]*float64{}
	for _, q := range report.queries() {
		row := make([]*float64, 1320)
		values[q.Name] = row
		result.Series = append(result.Series, struct {
			Name   string
			Values []*float64
		}{q.Name, row})
		for i := range row {
			phase := i % 660
			value := float64(i)
			switch q.Name {
			case "sensor":
				if phase >= 150 && phase < 200 {
					continue
				}
			case "temperature":
				if i%10 != 0 {
					continue
				}
			case "peak":
				if phase == 350 {
					value += 150
				}
			case "lap":
				value = float64(i/660 + 1)
			}
			row[i] = &value
		}
	}
	if err := report.verify(result); err != nil {
		t.Fatal(err)
	}
	for name, i := range map[string]int{"lap": 660, "sensor": 810, "temperature": 1, "peak": 1010, "filled": 178, "reference": 200, "current": 44} {
		old := values[name][i]
		wrong := -42.0
		values[name][i] = &wrong
		if name == "reference" {
			values[name][i] = nil
		}
		if err := report.verify(result); err == nil {
			t.Errorf("accepted wrong %s[%d]", name, i)
		}
		values[name][i] = old
	}
	result.Series = result.Series[:1]
	if err := report.verify(result); err == nil {
		t.Fatal("accepted missing series")
	}
	parsed, err := url.Parse(report.QueryPath())
	if err != nil || parsed.Path != "/mapache-development/gr26-check/queries" {
		t.Fatal(parsed, err)
	}
	var queries []metric
	if err := json.Unmarshal([]byte(parsed.Query().Get("queries")), &queries); err != nil || len(queries) != 7 {
		t.Fatal("query link", err)
	}
	for _, q := range queries {
		if !strings.Contains(q.Expr, "{upload:upl_fixture}") {
			t.Errorf("unscoped query %s", q.Expr)
		}
	}
}

func TestCheckFailureReport(t *testing.T) {
	var report Report
	report.record("Metrics", "", io.ErrUnexpectedEOF)
	var out bytes.Buffer
	if err := report.write(&out, true); err != nil {
		t.Fatal(err)
	}
	var got Report
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Passed || len(got.Checks) != 1 || got.Checks[0].Passed || got.Checks[0].Detail != io.ErrUnexpectedEOF.Error() {
		t.Fatal(out.String(), err)
	}
}
