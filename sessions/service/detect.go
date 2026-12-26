package service

import (
	"math"
	"slices"
)

// Times here are unix milliseconds, and spans end exclusive.
type Span struct {
	Start, End int64
}

func (s Span) Len() int64 { return s.End - s.Start }

func (s Span) Overlap(o Span) int64 {
	return max(0, min(s.End, o.End)-max(s.Start, o.Start))
}

type Fix struct {
	T        int64
	Lat, Lon float64
}

// Rules are a vehicle's settings in milliseconds and meters; zero turns a
// rule off.
type Rules struct {
	Gap              int64
	Stationary       int64
	StationaryMeters float64
	JumpMeters       float64
	Min              int64
}

// Detect splits a vehicle's activity into sessions. A session ends where the
// data stops for longer than Gap, where the vehicle stays within
// StationaryMeters for at least Stationary (that stretch belongs to neither
// side), or where its position jumps further than JumpMeters between fixes.
// Sessions shorter than Min are dropped.
func Detect(activity []int64, bucket int64, fixes []Fix, r Rules) []Span {
	still := stationary(fixes, bucket, r)
	breaks := jumps(fixes, r)
	var spans []Span
	var cur *Span
	prev := int64(math.MinInt64)
	si, bi := 0, 0
	parked := false
	for _, t := range activity {
		for si < len(still) && still[si].End <= t {
			si++
		}
		if si < len(still) && still[si].Start <= t {
			parked = true
			continue
		}
		split := cur == nil || parked || (r.Gap > 0 && t-prev > r.Gap)
		parked = false
		for bi < len(breaks) && breaks[bi] <= t {
			if breaks[bi] > prev {
				split = true
			}
			bi++
		}
		if split {
			if cur != nil {
				spans = append(spans, *cur)
			}
			cur = &Span{Start: t}
		}
		cur.End = t + bucket
		prev = t
	}
	if cur != nil {
		spans = append(spans, *cur)
	}
	return slices.DeleteFunc(spans, func(s Span) bool { return s.Len() < r.Min })
}

// stationary finds the stretches where every fix stays within
// StationaryMeters of the first for at least Stationary.
func stationary(fixes []Fix, bucket int64, r Rules) []Span {
	if r.Stationary <= 0 || r.StationaryMeters <= 0 {
		return nil
	}
	var out []Span
	for i := 0; i < len(fixes); {
		j := i + 1
		for j < len(fixes) && distance(fixes[i], fixes[j]) <= r.StationaryMeters {
			j++
		}
		if last := fixes[j-1].T; last-fixes[i].T >= r.Stationary {
			out = append(out, Span{Start: fixes[i].T, End: last + bucket})
		}
		i = j
	}
	return out
}

// jumps are the times of fixes too far from the one before to have been
// driven there.
func jumps(fixes []Fix, r Rules) []int64 {
	if r.JumpMeters <= 0 {
		return nil
	}
	var out []int64
	for i := 1; i < len(fixes); i++ {
		if distance(fixes[i-1], fixes[i]) > r.JumpMeters {
			out = append(out, fixes[i].T)
		}
	}
	return out
}

// Subtract removes the locked spans from each span, keeping the pieces at
// least min long.
func Subtract(spans, locked []Span, minLen int64) []Span {
	var out []Span
	for _, s := range spans {
		pieces := []Span{s}
		for _, l := range locked {
			var next []Span
			for _, p := range pieces {
				if p.Overlap(l) == 0 {
					next = append(next, p)
					continue
				}
				if l.Start > p.Start {
					next = append(next, Span{p.Start, l.Start})
				}
				if l.End < p.End {
					next = append(next, Span{l.End, p.End})
				}
			}
			pieces = next
		}
		for _, p := range pieces {
			if p.Len() >= max(minLen, 1) {
				out = append(out, p)
			}
		}
	}
	return out
}

// Stats are what a session covered: meters along its fixes, leaving out
// jumps, and its top speed.
type Stats struct {
	DistanceM *float64
	MaxSpeed  *float64
}

func statsFor(s Span, fixes []Fix, speeds [][2]float64, jumpMeters float64) Stats {
	var st Stats
	var dist float64
	var have bool
	var prev *Fix
	for i := range fixes {
		f := &fixes[i]
		if f.T < s.Start || f.T >= s.End {
			continue
		}
		have = true
		if prev != nil {
			if d := distance(*prev, *f); jumpMeters <= 0 || d <= jumpMeters {
				dist += d
			}
		}
		prev = f
	}
	if have {
		st.DistanceM = &dist
	}
	for _, p := range speeds {
		t := int64(p[0])
		if t < s.Start || t >= s.End {
			continue
		}
		if st.MaxSpeed == nil || p[1] > *st.MaxSpeed {
			v := p[1]
			st.MaxSpeed = &v
		}
	}
	return st
}

const earthRadius = 6_371_008.8

func distance(a, b Fix) float64 {
	rad := math.Pi / 180
	dLat := (b.Lat - a.Lat) * rad
	dLon := (b.Lon - a.Lon) * rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(a.Lat*rad)*math.Cos(b.Lat*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadius * math.Asin(math.Min(1, math.Sqrt(h)))
}

// fixesOf pairs latitude and longitude readings from the same bucket.
func fixesOf(lat, lon [][2]float64) []Fix {
	lons := make(map[int64]float64, len(lon))
	for _, p := range lon {
		lons[int64(p[0])] = p[1]
	}
	var out []Fix
	for _, p := range lat {
		t := int64(p[0])
		if l, ok := lons[t]; ok {
			out = append(out, Fix{T: t, Lat: p[1], Lon: l})
		}
	}
	return out
}
