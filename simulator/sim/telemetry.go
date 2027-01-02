package sim

import (
	"math"
	"time"
)

const queryLap = 66 * time.Second

type drive struct {
	period time.Duration
	lap    time.Duration
	query  bool
}

func (o Options) drive(start time.Time) drive {
	d := drive{period: o.period(), lap: queryLap, query: o.Scenario == "query"}
	if o.Days > 0 && !d.query {
		d.lap = time.Duration(64+start.YearDay()%5) * time.Second
	}
	return d
}

type reading struct {
	Name  string  `json:"name"`
	TS    int64   `json:"ts"`
	Value float64 `json:"value"`
}

type batch struct {
	Signals []reading `json:"signals"`
}

// One closed course in local east/north metres. Different practice runs vary
// the pace without moving the track. The derivative gives velocity in m/s.
func motion(seconds, lapSeconds float64) (east, north, vx, vy float64) {
	w := 2 * math.Pi / lapSeconds
	t := w * seconds
	east = 245*math.Sin(t) + 24*math.Sin(2*t)
	north = 137*math.Cos(t) + 16*math.Sin(3*t)
	vx = w * (245*math.Cos(t) + 48*math.Cos(2*t))
	vy = w * (-137*math.Sin(t) + 48*math.Cos(3*t))
	return
}

func (b *batch) sample(at time.Time, elapsed time.Duration, d drive) {
	s := elapsed.Seconds()
	lapSeconds := d.lap.Seconds()
	x, y, vx, vy := motion(s, lapSeconds)
	speed := math.Hypot(vx, vy)
	// The dynamics should be identical at a given instant regardless of logger rate.
	const delta = 0.1
	_, _, prevX, prevY := motion(s-delta, lapSeconds)
	accel := (speed - math.Hypot(prevX, prevY)) / delta

	// Approximate longitudinal tyre force, rolling resistance and drag.
	force := 300*accel + 45 + 0.58*speed*speed
	throttle := min(100, max(0, force/16))
	brake := min(100, max(0, -force/18))
	power := force * speed // mechanical watts
	if power < 0 {
		power *= 0.65 // regenerative braking
	} else {
		power /= 0.9
	}
	power += 600 // auxiliary load
	volts := 405 - 10*(1-math.Exp(-s/900)) - 0.09*power/400
	temp := 35 + 34*(1-math.Exp(-s/200)) + 0.12*speed

	const lat = 34.415
	const metresPerDegree = 111320
	add := func(name string, value float64) {
		b.Signals = append(b.Signals, reading{name, at.UnixMicro(), math.Round(value*1e7) / 1e7})
	}
	// Mapache's default universal mappings and session detector use phone.gps.*.
	add("phone.gps.latitude", lat+y/metresPerDegree)
	add("phone.gps.longitude", -119.85+x/(metresPerDegree*math.Cos(lat*math.Pi/180)))
	add("phone.gps.altitude", 14+0.015*y)
	add("phone.gps.course", math.Mod(360+math.Atan2(vx, vy)*180/math.Pi, 360))
	add("phone.gps.speed", speed)
	add("vdm.throttle", throttle)
	add("vdm.brake", brake)
	add("inverter.motor_rpm", math.Round(speed*60*5/(2*math.Pi*0.23)))
	add("inverter.motor_temp", temp)
	add("bcu.pack_voltage", volts)
	add("bcu.pack_current", power/volts)

	// Give queries a known reference for missing data, downsampling and
	// outliers while preserving the normal signals for direct comparisons.
	if d.query {
		phase := elapsed % d.lap
		add("sim.lap", float64(1+elapsed/d.lap))
		if phase < 15*time.Second || phase >= 20*time.Second {
			add("sim.speed", speed)
		}
		current := power / volts
		if phase == 35*time.Second {
			current += 150
		}
		add("sim.pack_current", current)
		if elapsed%time.Second == 0 {
			add("sim.motor_temp", temp)
		}
	}
}
