import { faults } from '@/components/dashboard/mock-data'
import { signals } from '@/mocks/signals'
import type { Delta, DeltaCurve, EventKind, Lap, SessionEvent } from './query'

// One stand-in recording shared by every vehicle; mock data is never keyed by
// vehicle, since it is placeholder data until the query service exists.
export const START = Date.UTC(2026, 8, 19, 17, 0, 0) * 1000
export const END = START + 1834 * 1_000_000

const NOMINAL_LAP = 78
const LAPS = 22
const FIRST_LAP = 22
const SECTOR_ENDS = [0.34, 0.68, 1]
const SPEEDS = new Set(['vdm.speed', 'wheels.fl_speed', 'wheels.rl_speed'])

type MockLap = { start: number; duration: number; early: number; late: number }

// Each lap covers the same track at its own pace: slower or faster overall,
// and unevenly through the lap.
const shapes: MockLap[] = []
for (let i = 0, start = FIRST_LAP; i < LAPS; i++) {
  const duration = 79.4 + 1.6 * Math.sin(i * 1.7) + 1.1 * Math.cos(i * 0.6) + (i === 0 ? 3 : 0)
  shapes.push({ start, duration, early: 0.09 * Math.sin(i * 2.3), late: 0.07 * Math.cos(i * 1.3) })
  start += duration
}
const FINISH = shapes[LAPS - 1].start + shapes[LAPS - 1].duration

const progressAt = (l: MockLap, f: number) =>
  f + (l.early * Math.sin(2 * Math.PI * f)) / (2 * Math.PI) + (l.late * Math.sin(4 * Math.PI * f)) / (4 * Math.PI)
const paceAt = (l: MockLap, f: number) =>
  ((1 + l.early * Math.cos(2 * Math.PI * f) + l.late * Math.cos(4 * Math.PI * f)) * NOMINAL_LAP) / l.duration

// Seconds into a lap at which a fraction of it has been covered.
function secondsAt(l: MockLap, progress: number) {
  let lo = 0
  let hi = 1
  for (let i = 0; i < 40; i++) {
    const mid = (lo + hi) / 2
    if (progressAt(l, mid) < progress) lo = mid
    else hi = mid
  }
  return ((lo + hi) / 2) * l.duration
}

// The mock signals repeat every nominal lap, so real time is bent to match.
function bend(t: number): { t: number; pace: number } {
  if (t < FIRST_LAP) return { t: t - FIRST_LAP, pace: 1 }
  if (t >= FINISH) return { t: LAPS * NOMINAL_LAP + t - FINISH, pace: 1 }
  let i = Math.min(Math.floor((t - FIRST_LAP) / NOMINAL_LAP), LAPS - 1)
  while (t < shapes[i].start) i--
  while (i < LAPS - 1 && t >= shapes[i + 1].start) i++
  const l = shapes[i]
  const f = (t - l.start) / l.duration
  return { t: (i + progressAt(l, f)) * NOMINAL_LAP, pace: paceAt(l, f) }
}

const byName = new Map(signals.map((s) => [s.name, s]))

export function valueOf(name: string, ts: number) {
  const signal = byName.get(name)!
  const seconds = (ts - START) / 1_000_000
  if (signal.states) return signal.at(seconds)
  const bent = bend(seconds)
  return SPEEDS.has(name) ? signal.at(bent.t) * bent.pace : signal.at(bent.t)
}

const micros = (seconds: number) => START + Math.round(seconds * 1_000_000)

export const laps: Lap[] = shapes.map((l, i) => {
  const ends = SECTOR_ENDS.map((p) => Math.round(secondsAt(l, p) * 1_000_000))
  const t0 = micros(l.start)
  return { number: i + 1, t0, t1: micros(l.start + l.duration), sectors: ends.map((e, k) => e - (ends[k - 1] ?? 0)) }
})

const lapAt = (t: number) => laps.find((l) => t >= l.t0 && t < l.t1)?.number ?? null

const RATE = 10
const HARD_BRAKING = -0.62
const HARD_CORNERING = 1.2

function runs(name: string, test: (v: number) => boolean, minSeconds: number) {
  const found: { t0: number; t1: number; peak: number }[] = []
  let run: (typeof found)[number] | null = null
  for (let i = 0; i <= ((END - START) / 1_000_000) * RATE; i++) {
    const t = START + (i * 1_000_000) / RATE
    const v = valueOf(name, t)
    if (!test(v)) continue
    if (run && t - run.t1 <= 600_000) {
      run.t1 = t
      if (Math.abs(v) > Math.abs(run.peak)) run.peak = v
    } else {
      run = { t0: t, t1: t, peak: v }
      found.push(run)
    }
  }
  return found.filter((r) => r.t1 - r.t0 >= minSeconds * 1_000_000)
}

function detectEvents(): SessionEvent[] {
  const moment = (
    kind: EventKind,
    source: string,
    list: ReturnType<typeof runs>,
    title: (r: (typeof list)[0]) => string,
  ) => list.map((r, i) => ({ id: `${kind}-${i}`, kind, title: title(r), source, t0: r.t0, t1: r.t1, lap: lapAt(r.t0) }))
  const alerts = faults.map((f, i): SessionEvent => {
    const [m, s] = f.at.split(':').map(Number)
    const t = micros(m * 60 + s)
    const { severity, message: title, source } = f
    return { id: `alert-${i}`, kind: 'alert', severity, title, source, t0: t, t1: t + 2_000_000, lap: lapAt(t) }
  })
  const notes = [
    { lap: 5, title: 'Rear steps out on turn-in at the second corner', source: 'Driver debrief' },
    { lap: 13, title: 'Front 11.5 psi, rear 12.0 psi hot', source: 'Crew' },
    { lap: 20, title: 'Best braking marker so far, hold it', source: 'Engineer' },
  ].map(({ lap, title, source }, i): SessionEvent => {
    const t = laps[lap - 1].t0 + 18_000_000
    return { id: `note-${i}`, kind: 'note', title, source, t0: t, t1: t + 3_000_000, lap }
  })
  return [
    ...alerts,
    ...notes,
    ...moment(
      'brake',
      'IMU',
      runs('imu.accel_long', (v) => v < HARD_BRAKING, 0.3),
      (r) => `Heavy braking ${r.peak.toFixed(2)} g`,
    ),
    ...moment(
      'corner',
      'IMU',
      runs('imu.accel_lat', (v) => Math.abs(v) > HARD_CORNERING, 0.3),
      (r) => `Hard cornering ${Math.abs(r.peak).toFixed(2)} g ${r.peak > 0 ? 'right' : 'left'}`,
    ),
    ...moment(
      'throttle',
      'Pedals',
      runs('pedals.apps1', (v) => v > 95, 1.5),
      (r) => `Full throttle ${((r.t1 - r.t0) / 1_000_000).toFixed(1)} s`,
    ),
  ].sort((a, b) => a.t0 - b.t0)
}

let detected: SessionEvent[] | null = null
export const events = () => (detected ??= detectEvents())

const STEPS = 200
const progress = Float64Array.from({ length: STEPS + 1 }, (_, i) => i / STEPS)

export function delta(within: Lap[], referenceStart?: number): Delta | null {
  if (within.length === 0) return null
  const fastest = within.reduce((a, b) => (b.t1 - b.t0 < a.t1 - a.t0 ? b : a))
  const reference = within.find((l) => l.t0 === referenceStart) ?? fastest
  const times = (l: Lap) => progress.map((p) => secondsAt(shapes[l.number - 1], p))
  const base = times(reference)
  const curves = within.map((l): DeltaCurve => {
    const t = times(l)
    return {
      lap: l.number,
      t0: l.t0,
      t1: l.t1,
      progress,
      at: t.map((s) => s * 1_000_000),
      seconds: t.map((s, i) => s - base[i]),
    }
  })
  return { reference: reference.number, curves }
}
