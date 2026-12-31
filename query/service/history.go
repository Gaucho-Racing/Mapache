package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gaucho-racing/mapache/query/database"
)

// Stats is what a request cost, for the editor to show next to results.
type Stats struct {
	ElapsedMS    float64  `json:"elapsed_ms"`
	StorageMS    float64  `json:"storage_ms"`
	RowsRead     uint64   `json:"rows_read"`
	BytesRead    uint64   `json:"bytes_read"`
	Buckets      int      `json:"buckets"`
	StepMS       float64  `json:"step_ms"`
	Statements   []string `json:"statements"`
	rowsCounter  atomic.Uint64
	bytesCounter atomic.Uint64
}

func (s *Stats) context(ctx context.Context) context.Context {
	return clickhouse.Context(ctx, clickhouse.WithProgress(func(p *clickhouse.Progress) {
		s.rowsCounter.Add(p.Rows)
		s.bytesCounter.Add(p.Bytes)
	}))
}

func (s *Stats) finish(start time.Time) {
	s.RowsRead = s.rowsCounter.Load()
	s.BytesRead = s.bytesCounter.Load()
	s.ElapsedMS = ms(time.Since(start))
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

var aggSQL = map[string]string{
	"avg":    "avg(value)",
	"min":    "min(value)",
	"max":    "max(value)",
	"sum":    "sum(value)",
	"count":  "toFloat64(count())",
	"first":  "argMin(value, ts)",
	"last":   "argMax(value, ts)",
	"stddev": "stddevPop(value)",
	"median": "quantile(0.5)(value)",
	"p50":    "quantile(0.5)(value)",
	"p75":    "quantile(0.75)(value)",
	"p90":    "quantile(0.9)(value)",
	"p95":    "quantile(0.95)(value)",
	"p99":    "quantile(0.99)(value)",
}

var filterColumn = map[string]string{"device": "device_id", "upload": "upload_id", "schema": "can_schema_id"}

// group is refs that share filters and a mapping, read in one scan. names
// are the stored signals it reads; as is the names each was asked for by.
type group struct {
	filters []Filter
	mapping Source
	names   []string
	as      map[string][]string
	aggs    []string
}

func groups(refs []*Ref, sources Sources) []*group {
	byKey := map[string]*group{}
	var out []*group
	for _, r := range refs {
		src := sources.of(r.Name)
		k := filterKey(r.Filters) + "|" + src.valueSQL()
		g := byKey[k]
		if g == nil {
			g = &group{filters: r.Filters, mapping: Source{Scale: src.Scale, Offset: src.Offset}, as: map[string][]string{}}
			byKey[k] = g
			out = append(out, g)
		}
		if !slices.Contains(g.names, src.Name) {
			g.names = append(g.names, src.Name)
		}
		if !slices.Contains(g.as[src.Name], r.Name) {
			g.as[src.Name] = append(g.as[src.Name], r.Name)
		}
		if !slices.Contains(g.aggs, r.Agg) {
			g.aggs = append(g.aggs, r.Agg)
		}
	}
	return out
}

// storedNames is every stored signal the groups read.
func storedNames(gs []*group) []string {
	var out []string
	for _, g := range gs {
		for _, n := range g.names {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

func (g *group) where(orgID, vehicleID string) (string, []any) {
	sql := "org_id = ? AND vehicle_id = ? AND name IN ?"
	args := []any{orgID, vehicleID, g.names}
	for _, f := range g.filters {
		op := "="
		if f.Negate {
			op = "!="
		}
		sql += fmt.Sprintf(" AND %s %s ?", filterColumn[f.Key], op)
		args = append(args, f.Value)
	}
	return sql, args
}

// Buckets holds each ref's aggregated value per bucket index.
type Buckets map[string]map[int64]float64

func bucketKey(r *Ref) string { return r.key() + "|" + r.Agg }

// FetchBuckets aggregates stored readings into the grid's buckets for every
// ref of the plan, one scan per distinct set of filters and mapping.
func FetchBuckets(ctx context.Context, orgID, vehicleID string, refs []*Ref, sources Sources, step time.Duration, from, to time.Time, stats *Stats) (Buckets, error) {
	out := Buckets{}
	stepUS := step.Microseconds()
	for _, g := range groups(refs, sources) {
		where, args := g.where(orgID, vehicleID)
		cols := make([]string, len(g.aggs))
		for i, a := range g.aggs {
			cols[i] = strings.ReplaceAll(aggSQL[a], "value", g.mapping.valueSQL())
		}
		sql := fmt.Sprintf(`SELECT name, intDiv(toUnixTimestamp64Micro(ts), %d) AS k, %s
FROM signal
WHERE %s AND ts >= ? AND ts < ?
GROUP BY name, k`, stepUS, strings.Join(cols, ", "), where)
		stats.Statements = append(stats.Statements, sql)
		start := time.Now()
		rows, err := database.CH.Query(stats.context(ctx), sql, append(args, from, to)...)
		if err != nil {
			return nil, fmt.Errorf("read buckets: %w", err)
		}
		values := make([]float64, len(g.aggs))
		dest := make([]any, 0, len(values)+2)
		var name string
		var k int64
		dest = append(dest, &name, &k)
		for i := range values {
			dest = append(dest, &values[i])
		}
		for rows.Next() {
			if err := rows.Scan(dest...); err != nil {
				rows.Close()
				return nil, fmt.Errorf("read buckets: %w", err)
			}
			for _, asked := range g.as[name] {
				for i, a := range g.aggs {
					key := asked + filterKey(g.filters) + "|" + a
					m := out[key]
					if m == nil {
						m = map[int64]float64{}
						out[key] = m
					}
					m[k] = values[i]
				}
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, fmt.Errorf("read buckets: %w", err)
		}
		stats.StorageMS += ms(time.Since(start))
	}
	return out, nil
}

// Series lays a ref's buckets out on the grid, NaN where it has none.
func (b Buckets) Series(r *Ref, g Grid) []float64 {
	out := make([]float64, g.N)
	m := b[bucketKey(r)]
	for i := range out {
		v, ok := m[g.Start+int64(i)]
		if !ok {
			v = math.NaN()
		}
		out[i] = v
	}
	return out
}

// Reading is one stored or live reading with what filters can match on.
type Reading struct {
	Name     string
	TS       int64
	Value    float64
	DeviceID string
	UploadID string
	SchemaID string
}

func (r Reading) matches(fs []Filter) bool {
	for _, f := range fs {
		var v string
		switch f.Key {
		case "device":
			v = r.DeviceID
		case "upload":
			v = r.UploadID
		case "schema":
			v = r.SchemaID
		}
		if (v == f.Value) == f.Negate {
			return false
		}
	}
	return true
}

// FetchReadings is every raw reading of names since from, for live queries
// to seed the buckets they still update.
func FetchReadings(ctx context.Context, orgID, vehicleID string, names []string, from time.Time, stats *Stats) ([]Reading, error) {
	const sql = `SELECT name, toUnixTimestamp64Micro(ts), value, device_id, upload_id, can_schema_id
FROM signal
WHERE org_id = ? AND vehicle_id = ? AND name IN ? AND ts >= ?`
	stats.Statements = append(stats.Statements, sql)
	start := time.Now()
	rows, err := database.CH.Query(stats.context(ctx), sql, orgID, vehicleID, names, from)
	if err != nil {
		return nil, fmt.Errorf("read readings: %w", err)
	}
	defer rows.Close()
	var out []Reading
	for rows.Next() {
		var r Reading
		if err := rows.Scan(&r.Name, &r.TS, &r.Value, &r.DeviceID, &r.UploadID, &r.SchemaID); err != nil {
			return nil, fmt.Errorf("read readings: %w", err)
		}
		out = append(out, r)
	}
	stats.StorageMS += ms(time.Since(start))
	return out, rows.Err()
}

// aggregate computes agg over one bucket's readings, given in any order.
func aggregate(agg string, ts []int64, vs []float64) float64 {
	if len(vs) == 0 {
		return math.NaN()
	}
	switch agg {
	case "avg":
		return sum(vs) / float64(len(vs))
	case "min":
		return slices.Min(vs)
	case "max":
		return slices.Max(vs)
	case "sum":
		return sum(vs)
	case "count":
		return float64(len(vs))
	case "first", "last":
		best := 0
		for i := range ts {
			if agg == "first" && ts[i] < ts[best] || agg == "last" && ts[i] > ts[best] {
				best = i
			}
		}
		return vs[best]
	case "stddev":
		return stddev(vs)
	case "median", "p50":
		return quantile(slices.Clone(vs), 0.5)
	case "p75":
		return quantile(slices.Clone(vs), 0.75)
	case "p90":
		return quantile(slices.Clone(vs), 0.9)
	case "p95":
		return quantile(slices.Clone(vs), 0.95)
	case "p99":
		return quantile(slices.Clone(vs), 0.99)
	}
	return math.NaN()
}

// Result is one query's values on the grid.
type Result struct {
	Name   string `json:"name"`
	Expr   string `json:"expr"`
	Values Values `json:"values"`
}

type Response struct {
	StartMS  float64  `json:"start_ms"`
	StepMS   float64  `json:"step_ms"`
	Series   []Result `json:"series"`
	Stats    *Stats   `json:"stats"`
	Warnings []string `json:"warnings"`
}

// Run evaluates queries over stored readings between from and to.
func Run(ctx context.Context, orgID, vehicleID string, queries []Query, from, to time.Time, interval time.Duration, points int) (*Response, error) {
	start := time.Now()
	if !to.After(from) {
		return nil, invalid("to must be after from")
	}
	plan, err := Compile(queries)
	if err != nil {
		return nil, err
	}
	step, err := plan.Step(to.Sub(from), interval, points)
	if err != nil {
		return nil, err
	}
	g := GridFor(from, to, step)
	stats := &Stats{Buckets: g.N, StepMS: ms(step), Statements: []string{}}
	sources, err := Resolve(ctx, orgID, vehicleID, plan.Names())
	if err != nil {
		return nil, err
	}
	b, err := FetchBuckets(ctx, orgID, vehicleID, plan.refs, sources, step, g.StartTime(), g.EndTime(), stats)
	if err != nil {
		return nil, err
	}
	results, err := plan.Evaluate(g, func(r *Ref) []float64 { return b.Series(r, g) })
	if err != nil {
		return nil, err
	}
	resp := &Response{StartMS: float64(g.StartTime().UnixMilli()), StepMS: ms(step), Stats: stats, Warnings: []string{}}
	for _, q := range plan.Visible(queries) {
		resp.Series = append(resp.Series, Result{Name: q.Name, Expr: q.Expr, Values: results[q.Name]})
	}
	for _, r := range plan.refs {
		if len(b[bucketKey(r)]) == 0 {
			resp.Warnings = append(resp.Warnings, fmt.Sprintf("%s has no readings in this range", r.Name+filterKey(r.Filters)))
		}
	}
	stats.finish(start)
	return resp, nil
}
