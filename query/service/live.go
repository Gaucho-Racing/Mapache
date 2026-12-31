package service

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/gaucho-racing/mapache/query/config"
)

var errLiveUnavailable = errors.New("the live feed is unavailable right now")

// LiveRequest subscribes to queries over a window that slides with the
// clock.
type LiveRequest struct {
	ID       string  `json:"id"`
	Queries  []Query `json:"queries"`
	Window   string  `json:"window"`
	Interval string  `json:"interval"`
	Points   int     `json:"points"`
}

// LiveUpdate is what a live query sends: the whole window on the first
// message, then only buckets from StartMS onwards that changed.
type LiveUpdate struct {
	Type          string   `json:"type"`
	ID            string   `json:"id"`
	WindowStartMS float64  `json:"window_start_ms"`
	StartMS       float64  `json:"start_ms"`
	StepMS        float64  `json:"step_ms"`
	Series        []Result `json:"series"`
	Lag           *Lag     `json:"lag,omitempty"`
	Stats         *Stats   `json:"stats,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
}

// Lag is how far behind the newest reading in an update was, measured on
// the server: from the device's timestamp, from ingest accepting it, and
// how long the engine held it.
type Lag struct {
	DeviceMS float64 `json:"device_ms"`
	IngestMS float64 `json:"ingest_ms"`
	EngineMS float64 `json:"engine_ms"`
	Late     int     `json:"late"`
}

// LiveQuery is one subscription's state: buckets still changing are kept as
// raw readings, older ones as aggregated values.
type LiveQuery struct {
	req    LiveRequest
	org    string
	veh    string
	plan   *Plan
	step   time.Duration
	stepUS int64
	n      int64
	hot    int64
	groups []*group
	stored []string

	frozen map[string]map[int64]float64
	raw    map[string]map[int64]map[int64]float64

	kNow, hotStart int64
	dirtyFrom      int64
	moved          bool
	sentStart      int64
	sent           map[string][]float64

	newestTS, newestSent, newestArrival int64
	late                                int
}

// ParseLive validates a subscription before anything is read.
func ParseLive(req LiveRequest) (*LiveQuery, error) {
	if req.ID == "" || len(req.ID) > 64 {
		return nil, invalid("a live query needs an id of up to 64 characters")
	}
	window, err := time.ParseDuration(req.Window)
	if err != nil || window < time.Second || window > config.MaxLiveWindow {
		return nil, invalid("window must be a duration between 1s and %s", config.MaxLiveWindow)
	}
	var interval time.Duration
	if req.Interval != "" {
		if interval, err = time.ParseDuration(req.Interval); err != nil {
			return nil, invalid("interval must be a duration such as 100ms")
		}
	}
	plan, err := Compile(req.Queries)
	if err != nil {
		return nil, err
	}
	step, err := plan.Step(window, interval, req.Points)
	if err != nil {
		return nil, err
	}
	q := &LiveQuery{
		req: req, plan: plan, step: step, stepUS: step.Microseconds(),
		n:      int64(math.Ceil(float64(window) / float64(step))),
		frozen: map[string]map[int64]float64{},
		raw:    map[string]map[int64]map[int64]float64{},
		sent:   map[string][]float64{},
	}
	q.hot = max(2, int64(math.Ceil(float64(5*time.Second)/float64(step))))
	q.dirtyFrom = math.MaxInt64
	return q, nil
}

// Run streams the query until ctx is done or send fails.
func (q *LiveQuery) Run(ctx context.Context, hub *Hub, orgID, vehicleID string, send func(*LiveUpdate) error) error {
	start := time.Now()
	q.org, q.veh = orgID, vehicleID
	sources, err := Resolve(ctx, orgID, vehicleID, q.plan.Names())
	if err != nil {
		return err
	}
	q.groups = groups(q.plan.refs, sources)
	q.stored = storedNames(q.groups)
	inbox := make(chan *liveMessage, 1024)
	leave, err := hub.Join(ctx, orgID, vehicleID, inbox)
	if err != nil {
		return err
	}
	defer leave()

	q.kNow = floorDiv(time.Now().UnixMicro(), q.stepUS)
	q.hotStart = q.kNow - q.hot + 1
	k0 := q.kNow - q.n + 1
	stats := &Stats{Statements: []string{}, Buckets: int(q.n), StepMS: ms(q.step)}
	frozen, err := FetchBuckets(ctx, orgID, vehicleID, q.plan.refs, sources, q.step,
		time.UnixMicro(k0*q.stepUS), time.UnixMicro(q.hotStart*q.stepUS), stats)
	if err != nil {
		return err
	}
	q.frozen = frozen
	readings, err := FetchReadings(ctx, orgID, vehicleID, q.stored, time.UnixMicro(q.hotStart*q.stepUS), stats)
	if err != nil {
		return err
	}
	for _, r := range readings {
		q.add(r)
	}
	q.drain(inbox)
	stats.finish(start)
	first, err := q.update("snapshot", true)
	if err != nil {
		return err
	}
	first.Stats = stats
	if err := send(first); err != nil {
		return err
	}

	tick := time.NewTicker(config.LiveTick)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case m := <-inbox:
			q.apply(m)
		case <-tick.C:
			q.drain(inbox)
			q.advance()
			if q.dirtyFrom == math.MaxInt64 && !q.moved {
				continue
			}
			u, err := q.update("update", false)
			if err != nil {
				return err
			}
			if u == nil {
				continue
			}
			if err := send(u); err != nil {
				return err
			}
		}
	}
}

func (q *LiveQuery) drain(inbox chan *liveMessage) {
	for {
		select {
		case m := <-inbox:
			q.apply(m)
		default:
			return
		}
	}
}

func (q *LiveQuery) apply(m *liveMessage) {
	names := q.stored
	for pi := range m.Parts {
		p := &m.Parts[pi]
		watched := false
		for _, n := range p.Names {
			for _, w := range names {
				if n == w {
					watched = true
				}
			}
		}
		if !watched {
			continue
		}
		for i := range p.TS {
			if q.add(p.reading(i)) {
				q.newestTS = max(q.newestTS, p.TS[i])
				q.newestSent = max(q.newestSent, m.SentAt)
				q.newestArrival = max(q.newestArrival, m.receivedAt)
			}
		}
	}
}

// add records one reading in every group it belongs to, reporting whether
// any query reads it.
func (q *LiveQuery) add(r Reading) bool {
	k := floorDiv(r.TS, q.stepUS)
	used := false
	for _, g := range q.groups {
		if !containsName(g.names, r.Name) || !r.matches(g.filters) {
			continue
		}
		if k < q.hotStart {
			q.late++
			return false
		}
		for _, asked := range g.as[r.Name] {
			key := asked + filterKey(g.filters)
			byK := q.raw[key]
			if byK == nil {
				byK = map[int64]map[int64]float64{}
				q.raw[key] = byK
			}
			bucket := byK[k]
			if bucket == nil {
				bucket = map[int64]float64{}
				byK[k] = bucket
			}
			bucket[r.TS] = g.mapping.apply(r.Value)
		}
		q.dirtyFrom = min(q.dirtyFrom, k)
		used = true
	}
	return used
}

func containsName(names []string, n string) bool {
	for _, x := range names {
		if x == n {
			return true
		}
	}
	return false
}

// advance moves the window to the clock, freezing buckets that leave the
// hot range and dropping those that leave the window.
func (q *LiveQuery) advance() {
	now := floorDiv(time.Now().UnixMicro(), q.stepUS)
	if now <= q.kNow {
		return
	}
	newHot := now - q.hot + 1
	for _, r := range q.plan.refs {
		key, bkey := r.key(), bucketKey(r)
		for k := q.hotStart; k < newHot; k++ {
			bucket := q.raw[key][k]
			if len(bucket) == 0 {
				continue
			}
			if q.frozen[bkey] == nil {
				q.frozen[bkey] = map[int64]float64{}
			}
			q.frozen[bkey][k] = aggregateBucket(r.Agg, bucket)
		}
	}
	for _, byK := range q.raw {
		for k := range byK {
			if k < newHot {
				delete(byK, k)
			}
		}
	}
	k0 := now - q.n + 1
	for _, byK := range q.frozen {
		for k := range byK {
			if k < k0 {
				delete(byK, k)
			}
		}
	}
	q.dirtyFrom = min(q.dirtyFrom, q.kNow)
	q.kNow, q.hotStart, q.moved = now, newHot, true
}

func aggregateBucket(agg string, bucket map[int64]float64) float64 {
	ts := make([]int64, 0, len(bucket))
	vs := make([]float64, 0, len(bucket))
	for t, v := range bucket {
		ts = append(ts, t)
		vs = append(vs, v)
	}
	return aggregate(agg, ts, vs)
}

func (q *LiveQuery) lookup(g Grid) Lookup {
	return func(r *Ref) []float64 {
		out := make([]float64, g.N)
		key, frozen := r.key(), q.frozen[bucketKey(r)]
		for i := range out {
			k := g.Start + int64(i)
			if k >= q.hotStart {
				if bucket := q.raw[key][k]; len(bucket) > 0 {
					out[i] = aggregateBucket(r.Agg, bucket)
					continue
				}
				out[i] = math.NaN()
				continue
			}
			v, ok := frozen[k]
			if !ok {
				v = math.NaN()
			}
			out[i] = v
		}
		return out
	}
}

// update evaluates the window and returns the buckets that differ from what
// was last sent, or nil when nothing does.
func (q *LiveQuery) update(kind string, full bool) (*LiveUpdate, error) {
	g := Grid{Start: q.kNow - q.n + 1, N: int(q.n), Step: q.step}
	results, err := q.plan.Evaluate(g, q.lookup(g))
	if err != nil {
		return nil, err
	}
	visible := q.plan.Visible(q.req.Queries)
	from := g.N
	if full {
		from = 0
	} else {
		for _, v := range visible {
			from = min(from, firstChange(results[v.Name], q.sent[v.Name], g.Start, q.sentStart))
		}
	}
	q.dirtyFrom, q.moved = math.MaxInt64, false
	if from == g.N && !full {
		q.sentStart = g.Start
		for _, v := range visible {
			q.sent[v.Name] = results[v.Name]
		}
		return nil, nil
	}
	u := &LiveUpdate{
		Type: kind, ID: q.req.ID,
		WindowStartMS: float64(g.Start*q.stepUS) / 1000,
		StartMS:       float64((g.Start+int64(from))*q.stepUS) / 1000,
		StepMS:        ms(q.step),
	}
	for _, v := range visible {
		u.Series = append(u.Series, Result{Name: v.Name, Expr: v.Expr, Values: results[v.Name][from:]})
		q.sent[v.Name] = results[v.Name]
	}
	q.sentStart = g.Start
	if q.newestTS > 0 {
		now := time.Now().UnixMicro()
		u.Lag = &Lag{
			DeviceMS: float64(now-q.newestTS) / 1000,
			IngestMS: float64(now-q.newestSent) / 1000,
			EngineMS: float64(now-q.newestArrival) / 1000,
			Late:     q.late,
		}
		q.newestTS, q.newestSent, q.newestArrival, q.late = 0, 0, 0, 0
	}
	return u, nil
}

// firstChange is the first index of cur, starting at bucket curStart, that
// differs from prev, which started at prevStart; len(cur) when none does.
func firstChange(cur, prev []float64, curStart, prevStart int64) int {
	for i, v := range cur {
		j := int(curStart-prevStart) + i
		if j < 0 || j >= len(prev) {
			return i
		}
		p := prev[j]
		if v != p && !(math.IsNaN(v) && math.IsNaN(p)) {
			return i
		}
	}
	return len(cur)
}
