// Deterministic stand-in telemetry so the mockup renders the same on every load.

function seeded(seed: number) {
  let a = seed
  return () => {
    a |= 0
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

const random = seeded(26)
const noise = (amount: number) => (random() - 0.5) * 2 * amount

const LAP_SECONDS = 78
export const SESSION_ELAPSED_SECONDS = 1834

// Sampled at 2 Hz for the whole session; the time range filter slices the tail.
const HZ = 2
export const time = Array.from({ length: SESSION_ELAPSED_SECONDS * HZ }, (_, i) => (i + 1) / HZ)

// A lap with three straights, each ending in a braking zone.
function smoothSpeed(t: number) {
  const p = (t % LAP_SECONDS) / LAP_SECONDS
  return 14 + 46 * (0.5 + 0.35 * Math.sin(p * Math.PI * 6 - 0.6) + 0.15 * Math.sin(p * Math.PI * 2))
}

export const speed = time.map((t) => smoothSpeed(t) + noise(0.6))

export const throttle = time.map((t) => {
  const accel = (smoothSpeed(t + 0.5) - smoothSpeed(t)) * HZ
  return Math.min(100, Math.max(0, accel > 0 ? 55 + accel * 9 + noise(2) : 4 + noise(2)))
})

export const brake = time.map((t) => {
  const accel = (smoothSpeed(t + 0.5) - smoothSpeed(t)) * HZ
  return accel < -1.2 ? Math.min(100, -accel * 14 + noise(3)) : 0
})

export function lastSeconds<T>(values: T[], seconds: number) {
  return values.slice(-seconds * HZ)
}

export type Lap = { lap: number; seconds: number }

export const laps: Lap[] = [79.8, 78.4, 77.9, 78.6, 77.2, 77.6, 78.9, 77.4, 77.8, 78.1, 77.5, 77.9, 78.3].map(
  (seconds, i) => ({ lap: i + 1, seconds }),
)

export const cellSegments = 6
export const cellsPerSegment = 16

export const cellTemps = Array.from({ length: cellSegments * cellsPerSegment }, (_, i) => {
  const segment = Math.floor(i / cellsPerSegment)
  const position = i % cellsPerSegment
  const middleHeat = 3.5 * Math.sin((position / (cellsPerSegment - 1)) * Math.PI)
  const segmentHeat = [0.5, 1.4, 2.6, 2.1, 1.0, 0.2][segment]
  const hotspot = segment === 2 && position === 7 ? 2.4 : 0
  return 34 + middleHeat + segmentHeat + hotspot + noise(0.6)
})

export const maxCellTemp = Math.max(...cellTemps)

const trend = (from: number, to: number, jitter: number) =>
  Array.from({ length: 24 }, (_, i) => from + ((to - from) * i) / 23 + noise(jitter))

export type Stat = {
  label: string
  value: string
  unit: string
  delta: string
  deltaGood: boolean
  trend: number[]
}

export const stats: Stat[] = [
  {
    label: 'Speed',
    value: speed[speed.length - 1].toFixed(1),
    unit: 'mph',
    delta: '+2.4 vs last lap avg',
    deltaGood: true,
    trend: speed.slice(-48).filter((_, i) => i % 2 === 0),
  },
  {
    label: 'Pack state of charge',
    value: '68',
    unit: '%',
    delta: '−12% this session',
    deltaGood: false,
    trend: trend(80, 68, 0.3),
  },
  {
    label: 'Max cell temp',
    value: maxCellTemp.toFixed(1),
    unit: '°C',
    delta: '+3.1 °C this session',
    deltaGood: false,
    trend: [...trend(38, maxCellTemp, 0.25).slice(0, -1), maxCellTemp],
  },
  {
    label: 'Motor power',
    value: '42.6',
    unit: 'kW',
    delta: 'Peak 71.3 kW',
    deltaGood: true,
    trend: trend(30, 42.6, 6),
  },
]

export type Severity = 'critical' | 'serious' | 'warning' | 'good'

export type Fault = { severity: Severity; source: string; message: string; at: string }

export const faults: Fault[] = [
  { severity: 'serious', source: 'BCU', message: 'Cell 3-08 over temperature warning threshold', at: '30:12' },
  { severity: 'warning', source: 'Inverter', message: 'DC bus voltage ripple above 4%', at: '27:45' },
  { severity: 'warning', source: 'Telemetry', message: 'Cellular link dropped for 2.1 s', at: '21:03' },
  { severity: 'good', source: 'VDM', message: 'Traction control re-enabled', at: '18:40' },
]

export type SessionRow = {
  name: string
  driver: string
  laps: number
  duration: string
  best: string
  status: 'live' | 'complete' | 'aborted'
  date: string
}

export const sessions: SessionRow[] = [
  {
    name: 'Endurance practice',
    driver: 'A. Rivera',
    laps: 23,
    duration: '30:34',
    best: '1:17.2',
    status: 'live',
    date: 'Today',
  },
  {
    name: 'Autocross run 4',
    driver: 'J. Chen',
    laps: 3,
    duration: '4:12',
    best: '0:58.9',
    status: 'complete',
    date: 'Yesterday',
  },
  {
    name: 'Autocross run 3',
    driver: 'J. Chen',
    laps: 3,
    duration: '4:20',
    best: '0:59.6',
    status: 'complete',
    date: 'Yesterday',
  },
  {
    name: 'Skidpad tuning',
    driver: 'M. Okafor',
    laps: 12,
    duration: '9:48',
    best: '0:05.1',
    status: 'aborted',
    date: 'Nov 29',
  },
  {
    name: 'Brake bedding',
    driver: 'A. Rivera',
    laps: 6,
    duration: '7:02',
    best: '1:21.0',
    status: 'complete',
    date: 'Nov 29',
  },
]
