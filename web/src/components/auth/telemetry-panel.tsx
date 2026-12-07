import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { QuotePanel } from '@/components/auth/quote-panel'
import {
  buildCircuit,
  classify,
  delta,
  formatLap,
  generateLap,
  lapTime,
  locate,
  type Circuit,
} from '@/components/auth/lap-sim'
import type { TimingClass } from '@/components/dashboard/mock-data'
import { SECTOR_BOUNDS, TRACK } from '@/components/dashboard/track'
import { TimingValue } from '@/components/hud/timing'
import { cn } from '@/lib/utils'

const FIRST_LAP = 17
const SHIFT_SEGMENTS = 15
const READOUT_INTERVAL_MS = 100

const timingStroke: Record<TimingClass, string> = {
  best: 'stroke-timing-best',
  personal: 'stroke-timing-personal',
  slower: 'stroke-timing-slower',
}

function shiftColor(i: number) {
  if (i < 5) return 'data-[lit=true]:bg-status-good'
  if (i < 10) return 'data-[lit=true]:bg-status-warning'
  if (i < 13) return 'data-[lit=true]:bg-status-critical'
  return 'data-[lit=true]:bg-timing-best'
}

type Lap = { number: number; sectors: number[]; startedAt: number }

type Session = {
  lap: Lap
  previous: number[]
  best: number[]
  bestSectors: number[]
  sectorTimings: (TimingClass | null)[]
}

// Fakes a session already under way: a best lap and a previous lap on record,
// and the current lap part way round.
function startSession(circuit: Circuit, now: number): Session {
  const best = generateLap(circuit).map((t) => t * 0.995)
  const previous = generateLap(circuit)
  const sectors = generateLap(circuit)
  return {
    lap: { number: FIRST_LAP, sectors, startedAt: now - sectors[0] * 0.8 * 1000 },
    previous,
    best,
    bestSectors: [...best],
    sectorTimings: [null, null, null],
  }
}

// Draws only [from, to] of a path normalised to pathLength=1.
function span(from: number, to: number) {
  return { pathLength: 1, strokeDasharray: `${to - from} ${1 - (to - from)}`, strokeDashoffset: -from }
}

export function TelemetryPanel() {
  const circuit = useMemo(() => buildCircuit(), [])
  const [session, setSession] = useState(() => startSession(circuit, performance.now()))
  // The animation loop owns the session; state mirrors it for rendering.
  const sessionRef = useRef(session)

  const car = useRef<SVGGElement>(null)
  const trail = useRef<SVGPathElement>(null)
  const speed = useRef<HTMLSpanElement>(null)
  const deltaText = useRef<HTMLSpanElement>(null)
  const lights = useRef<HTMLSpanElement[]>([])

  useEffect(() => {
    const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    let frame = 0
    let lastReadout = 0
    let lastLit = -1

    const render = (now: number) => {
      let current = sessionRef.current
      let elapsed = (now - current.lap.startedAt) / 1000

      const total = lapTime(current.lap.sectors)
      if (elapsed >= total) {
        current = finishLap(current, circuit, current.lap.startedAt + total * 1000)
        sessionRef.current = current
        setSession(current)
        elapsed = (now - current.lap.startedAt) / 1000
      }

      const position = locate(circuit, current.lap.sectors, elapsed)
      if (position.sector > 0 && current.sectorTimings[position.sector - 1] === null) {
        current = finishSector(current, position.sector - 1)
        sessionRef.current = current
        setSession(current)
      }

      const point = circuit.points[position.sample]
      car.current?.setAttribute('transform', `translate(${point.x} ${point.y})`)
      const tail = Math.max(0, position.fraction - 0.06)
      trail.current?.setAttribute('stroke-dasharray', `${position.fraction - tail} ${1 - (position.fraction - tail)}`)
      trail.current?.setAttribute('stroke-dashoffset', String(-tail))

      const mph = circuit.mph[position.sample]
      const lit = Math.round(((mph - 20) / 45) * SHIFT_SEGMENTS)
      if (lit !== lastLit) {
        lights.current.forEach((el, i) => (el.dataset.lit = String(i < lit)))
        lastLit = lit
      }

      if (now - lastReadout > READOUT_INTERVAL_MS) {
        lastReadout = now
        if (speed.current) speed.current.textContent = mph.toFixed(1)
        if (deltaText.current) {
          const d = delta(current.lap.sectors, current.best, position)
          deltaText.current.textContent = `${d < 0 ? '−' : '+'}${Math.abs(d).toFixed(2)}`
          deltaText.current.dataset.ahead = String(d < 0)
        }
      }

      if (!still) frame = requestAnimationFrame(render)
    }

    frame = requestAnimationFrame(render)
    return () => cancelAnimationFrame(frame)
  }, [circuit])

  const labels = SECTOR_BOUNDS.map(
    ([from, to]) => circuit.points[Math.round(((from + to) / 2) * (circuit.points.length - 1))],
  )
  const best = lapTime(session.best)

  return (
    <div aria-hidden className="relative flex h-full flex-col overflow-hidden bg-panel">
      <div className="absolute inset-0 [background-image:linear-gradient(var(--border)_1px,transparent_1px),linear-gradient(90deg,var(--border)_1px,transparent_1px)] [mask-image:radial-gradient(ellipse_at_center,black,transparent_75%)] [background-size:40px_40px]" />
      <div className="absolute -top-32 -left-32 size-[28rem] rounded-full bg-gr-purple/25 blur-[120px]" />
      <div className="absolute -right-24 -bottom-40 size-[26rem] rounded-full bg-gr-pink/20 blur-[120px]" />

      <div className="relative flex min-h-0 flex-1 items-center justify-center px-10 pt-24">
        <svg viewBox="0 0 310 200" className="w-full max-w-xl transform-gpu">
          <path d={TRACK} fill="none" className="stroke-muted" strokeWidth={16} strokeLinejoin="round" />
          <path d={TRACK} fill="none" className="stroke-chart-axis" strokeWidth={1.5} />
          {SECTOR_BOUNDS.map(([from, to], i) => {
            const timing = session.sectorTimings[i]
            return (
              timing && (
                <path
                  key={i}
                  d={TRACK}
                  fill="none"
                  className={timingStroke[timing]}
                  strokeWidth={3}
                  {...span(from + 0.004, to - 0.004)}
                />
              )
            )
          })}
          <path
            ref={trail}
            d={TRACK}
            fill="none"
            className="stroke-hud"
            strokeWidth={3}
            strokeLinecap="round"
            opacity={0.9}
            pathLength={1}
          />
          <line x1={60} x2={60} y1={140} y2={160} className="stroke-foreground" strokeWidth={2} strokeDasharray="2 2" />
          {labels.map((p, i) => (
            <text
              key={i}
              x={p.x}
              y={p.y - 14}
              textAnchor="middle"
              className="fill-muted-foreground font-mono text-[9px] tracking-widest"
            >
              S{i + 1}
            </text>
          ))}
          <g ref={car}>
            <circle r={10} className="fill-hud" opacity={0.25}>
              <animate attributeName="r" values="6;13;6" dur="1.6s" repeatCount="indefinite" />
            </circle>
            <circle r={4.5} className="fill-hud stroke-panel" strokeWidth={2} />
          </g>
        </svg>
      </div>

      <div className="relative space-y-5 p-8">
        <div className="flex gap-1">
          {Array.from({ length: SHIFT_SEGMENTS }, (_, i) => (
            <span
              key={i}
              ref={(el) => {
                if (el) lights.current[i] = el
              }}
              className={cn('h-1.5 flex-1 rounded-full bg-muted', shiftColor(i))}
            />
          ))}
        </div>
        <div className="grid grid-cols-4 gap-px overflow-hidden rounded-xl border bg-border">
          <Cell label="Speed">
            <span ref={speed} className="font-display text-3xl font-bold tabular-nums">
              0.0
            </span>
            <span className="ml-1 text-xs text-muted-foreground">mph</span>
          </Cell>
          <Cell label="Lap">
            <span className="font-display text-3xl font-bold tabular-nums">{session.lap.number}</span>
          </Cell>
          <Cell label="Best">
            <TimingValue
              key={best}
              value={formatLap(best)}
              timing="best"
              className="animate-in font-display text-3xl font-bold duration-700 fade-in"
            />
          </Cell>
          <Cell label="Delta">
            <span
              ref={deltaText}
              className="font-display text-3xl font-bold text-timing-personal tabular-nums data-[ahead=false]:text-timing-slower"
            >
              0.00
            </span>
          </Cell>
        </div>
        <QuotePanel />
      </div>
    </div>
  )
}

function finishSector(session: Session, sector: number): Session {
  const time = session.lap.sectors[sector]
  const timing = classify(time, session.bestSectors[sector], session.previous[sector])
  const bestSectors = [...session.bestSectors]
  bestSectors[sector] = Math.min(bestSectors[sector], time)
  const sectorTimings = [...session.sectorTimings]
  sectorTimings[sector] = timing
  return { ...session, bestSectors, sectorTimings }
}

function finishLap(session: Session, circuit: Circuit, at: number): Session {
  const done = finishSector(session, session.lap.sectors.length - 1)
  const sectors = done.lap.sectors
  return {
    ...done,
    previous: sectors,
    best: lapTime(sectors) < lapTime(done.best) ? sectors : done.best,
    lap: { number: done.lap.number + 1, sectors: generateLap(circuit), startedAt: at },
    sectorTimings: [null, null, null],
  }
}

function Cell({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="space-y-1 bg-background/80 px-4 py-3">
      <div className="text-xs text-muted-foreground">{label}</div>
      <div className="flex items-baseline">{children}</div>
    </div>
  )
}
