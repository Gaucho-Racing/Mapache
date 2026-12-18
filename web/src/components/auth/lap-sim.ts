import { SECTOR_BOUNDS, TRACK } from '@/components/dashboard/track'
import type { TimingClass } from '@/components/dashboard/mock-data'

const SAMPLES = 720
const MIN_MPH = 24
const MAX_MPH = 63
const NOMINAL_LAP = 77.9

export type Point = { x: number; y: number }

// The car's speed profile around the track, sampled at equal distances. Each
// lap replays it with its own sector times, so the car brakes for corners and
// runs out on the straights.
export type Circuit = {
  points: Point[]
  mph: number[]
  // Share of a nominal lap spent reaching each sample, 0 to 1.
  time: number[]
  // Arc-length fraction where each sector starts, plus 1 at the end.
  sectorStarts: number[]
  // Share of a nominal lap each sector takes.
  sectorShare: number[]
}

export function buildCircuit(): Circuit {
  const path = document.createElementNS('http://www.w3.org/2000/svg', 'path')
  path.setAttribute('d', TRACK)
  const length = path.getTotalLength()
  const points = Array.from({ length: SAMPLES }, (_, i) => {
    const p = path.getPointAtLength((i / SAMPLES) * length)
    return { x: p.x, y: p.y }
  })

  const heading = points.map((p, i) => {
    const next = points[(i + 1) % SAMPLES]
    return Math.atan2(next.y - p.y, next.x - p.x)
  })
  const turn = heading.map((_, i) => {
    let total = 0
    for (let k = -6; k < 6; k++) {
      const a = heading[(i + k + SAMPLES) % SAMPLES]
      const b = heading[(i + k + 1 + SAMPLES) % SAMPLES]
      total += Math.abs(Math.atan2(Math.sin(b - a), Math.cos(b - a)))
    }
    return total
  })
  const sharpest = Math.max(...turn)
  const mph = turn.map((t) => MAX_MPH - (MAX_MPH - MIN_MPH) * Math.min(1, (t / sharpest) * 1.4))

  // Limit how hard the car can accelerate out of and brake into each corner.
  const ds = length / SAMPLES
  const accel = 0.9
  const brake = 1.6
  for (let pass = 0; pass < 2; pass++) {
    for (let i = 0; i < SAMPLES * 2; i++) {
      const at = i % SAMPLES
      const prev = (at - 1 + SAMPLES) % SAMPLES
      mph[at] = Math.min(mph[at], Math.sqrt(mph[prev] ** 2 + 2 * accel * ds * 10))
    }
    for (let i = SAMPLES * 2; i > 0; i--) {
      const at = i % SAMPLES
      const next = (at + 1) % SAMPLES
      mph[at] = Math.min(mph[at], Math.sqrt(mph[next] ** 2 + 2 * brake * ds * 10))
    }
  }

  const time = [0]
  for (let i = 1; i <= SAMPLES; i++) time.push(time[i - 1] + 1 / mph[i - 1])
  const total = time[SAMPLES]
  for (let i = 0; i <= SAMPLES; i++) time[i] /= total

  const sectorStarts = [...SECTOR_BOUNDS.map(([from]) => from), 1]
  const timeAt = (fraction: number) => time[Math.round(fraction * SAMPLES)]
  const sectorShare = SECTOR_BOUNDS.map(([from, to]) => timeAt(to) - timeAt(from))
  return { points, mph, time, sectorStarts, sectorShare }
}

function gaussian() {
  return Math.sqrt(-2 * Math.log(1 - Math.random())) * Math.cos(2 * Math.PI * Math.random())
}

export function generateLap(circuit: Circuit) {
  const pace = 1 + gaussian() * 0.004
  return circuit.sectorShare.map((share) => {
    const mistake = Math.random() < 0.08 ? 0.01 + Math.random() * 0.02 : 0
    return NOMINAL_LAP * share * (pace + gaussian() * 0.006 + mistake)
  })
}

export const lapTime = (sectors: number[]) => sectors.reduce((a, b) => a + b, 0)

export type Position = { sample: number; fraction: number; sector: number; withinSector: number }

// Where the car is after `elapsed` seconds of a lap with these sector times.
export function locate(circuit: Circuit, sectors: number[], elapsed: number): Position {
  let sector = 0
  let start = 0
  while (sector < sectors.length - 1 && elapsed > start + sectors[sector]) {
    start += sectors[sector]
    sector++
  }
  const withinSector = Math.min(1, (elapsed - start) / sectors[sector])
  const { time, sectorStarts } = circuit
  const from = time[Math.round(sectorStarts[sector] * SAMPLES)]
  const to = time[Math.round(sectorStarts[sector + 1] * SAMPLES)]
  const target = from + (to - from) * withinSector

  let lo = 0
  let hi = SAMPLES
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if (time[mid] < target) lo = mid + 1
    else hi = mid
  }
  const sample = Math.min(lo, SAMPLES - 1)
  return { sample, fraction: sample / SAMPLES, sector, withinSector }
}

// How far ahead (negative) or behind the current lap is against the best lap
// at the same point on track.
export function delta(current: number[], best: number[], position: Position) {
  const sum = (times: number[]) =>
    times.slice(0, position.sector).reduce((a, b) => a + b, 0) + times[position.sector] * position.withinSector
  return sum(current) - sum(best)
}

export function classify(time: number, sessionBest: number, previous: number): TimingClass {
  if (time < sessionBest) return 'best'
  if (time < previous) return 'personal'
  return 'slower'
}

export function formatLap(seconds: number) {
  const minutes = Math.floor(seconds / 60)
  return `${minutes}:${(seconds - minutes * 60).toFixed(3).padStart(6, '0')}`
}
