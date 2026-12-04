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
  status: 'live' | 'processing' | 'complete' | 'aborted'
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

export type TimingClass = 'best' | 'personal' | 'slower'

export const live = {
  vehicle: 'GR26',
  session: 'Endurance practice',
  driver: 'A. Rivera',
  lap: 24,
  lastLap: '1:17.9',
  bestLap: '1:17.2',
  delta: -0.31,
  rpm: 5240,
  maxRpm: 6500,
  gear: 3,
  motorTemp: 68.4,
  inverterTemp: 52.1,
  packVoltage: 512.6,
  packCurrent: -84.2,
  soc: 68,
  linkQuality: 4,
  latencyMs: 112,
}

export const sectors: { label: string; time: string; timing: TimingClass | null }[] = [
  { label: 'S1', time: '24.81', timing: 'best' },
  { label: 'S2', time: '26.12', timing: 'personal' },
  { label: 'S3', time: '—', timing: null },
]

export type LapRow = { lap: number; time: string; sectors: [string, TimingClass][]; timing: TimingClass }

export const lapTable: LapRow[] = [
  {
    lap: 23,
    time: '1:17.9',
    timing: 'slower',
    sectors: [
      ['24.92', 'personal'],
      ['26.31', 'slower'],
      ['26.67', 'slower'],
    ],
  },
  {
    lap: 22,
    time: '1:17.5',
    timing: 'personal',
    sectors: [
      ['25.04', 'slower'],
      ['26.18', 'personal'],
      ['26.28', 'personal'],
    ],
  },
  {
    lap: 21,
    time: '1:18.3',
    timing: 'slower',
    sectors: [
      ['25.31', 'slower'],
      ['26.40', 'slower'],
      ['26.59', 'slower'],
    ],
  },
  {
    lap: 20,
    time: '1:17.2',
    timing: 'best',
    sectors: [
      ['24.88', 'best'],
      ['26.09', 'best'],
      ['26.23', 'best'],
    ],
  },
  {
    lap: 19,
    time: '1:17.8',
    timing: 'slower',
    sectors: [
      ['25.10', 'slower'],
      ['26.22', 'personal'],
      ['26.48', 'slower'],
    ],
  },
]

// Recent lateral/longitudinal acceleration samples (g), newest last.
export const gTrace = Array.from({ length: 60 }, (_, i) => {
  const t = SESSION_ELAPSED_SECONDS - 30 + i * 0.5
  const accel = (smoothSpeed(t + 0.5) - smoothSpeed(t)) * HZ
  return {
    lat: 1.25 * Math.sin((t / LAP_SECONDS) * Math.PI * 6 + 0.9) + noise(0.08),
    long: Math.max(-1.4, Math.min(0.7, accel * 0.09)) + noise(0.05),
  }
})

export const power = { drive: 42.6, regen: 8.1, peak: 71.3, perLap: 0.41 }
