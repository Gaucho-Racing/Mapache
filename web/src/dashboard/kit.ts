import { useRef, useState } from 'react'
import type { CatalogSignal, Lap, Latest, Query, Series } from './query'
import { readingAt } from './sample'
import { useFrame } from './store'
import { MAX_SPANS, toTime, visibleTimes, type Intent, type Span, type ViewState } from './view'

export const SECOND = 1_000_000
export const PANEL_CHROME = 60

export const spanColor = (index: number) => `series-${index + 1}`

// Every widget reads a window at the same resolution. Otherwise two of them
// would show different values for one signal at the same cursor, and each
// resolution would be a request of its own.
export const POINTS = 2048

// One series query per span, over the part of it on screen.
export function visibleSeries(view: ViewState, names: string[]): Query[] {
  return view.spans.map((span) => {
    const [from, to] = visibleTimes(view, span)
    return { kind: 'series', names, from, to, points: POINTS }
  })
}

// Series plus the last reading before the window, so a readout has a value
// even when a slow signal has no sample on screen yet. Two queries per span.
export function visibleReadings(view: ViewState, names: string[]): Query[] {
  return visibleSeries(view, names).flatMap((q): Query[] =>
    q.kind === 'series' ? [q, { kind: 'latest', names, at: q.from }] : [],
  )
}

export const timeAt = (view: ViewState, spanIndex: number, x: number) =>
  view.spans[spanIndex] ? toTime(view, view.spans[spanIndex], x, Infinity) : null

export function formatSeconds(us: number, decimals = 0) {
  const scale = 10 ** decimals
  const total = Math.floor((Math.abs(us) / SECOND) * scale + 1e-6) / scale
  const seconds = (total % 60).toFixed(decimals).padStart(decimals ? decimals + 3 : 2, '0')
  return `${us < 0 ? '−' : ''}${Math.floor(total / 60)}:${seconds}`
}

export const formatLap = (us: number) => formatSeconds(us, 2)

// x counts from the start of the recording, or of each span when they overlay.
export function formatX(view: ViewState, x: number, decimals = view.view[1] - view.view[0] < 30 * SECOND ? 1 : 0) {
  return formatSeconds(view.domain === 'time' ? x - view.session.t0 : x, decimals)
}

export function formatReading(signal: CatalogSignal | undefined, value: number | null | undefined) {
  if (value === null || value === undefined) return '–'
  return signal?.states?.[Math.round(value)] ?? value.toFixed(signal?.decimals ?? 1)
}

export function setText(el: Element | null | undefined, text: string) {
  if (el && el.textContent !== text) el.textContent = text
}

// The first span's readings at the cursor, as state. Only for small readout
// panels: it re-renders the caller, and only when a rounded value changes.
export function useReadings(
  view: ViewState,
  series: Map<string, Series>,
  before: Map<string, Latest>,
  names: string[],
) {
  const [readings, setReadings] = useState<Record<string, number | null>>({})
  const shown = useRef('')
  useFrame((frame) => {
    const t = timeAt(view, 0, frame.at)
    const next = Object.fromEntries(
      names.map((n) => {
        const reading = t === null ? null : readingAt(series.get(n), before.get(n), t)
        return [n, reading && Math.round(reading.value * 100) / 100]
      }),
    )
    const key = JSON.stringify(next)
    if (key === shown.current) return
    shown.current = key
    setReadings(next)
  })
  return readings
}

// Old enough that at least two samples are missing, allowing for the points
// being further apart than the signal's own rate on a wide window.
export function isStale(signal: CatalogSignal | undefined, series: Series | undefined, ts: number, t: number) {
  const n = series?.ts.length ?? 0
  const step = series && n > 1 ? (series.ts[n - 1] - series.ts[0]) / (n - 1) : 0
  return t - ts > 3 * Math.max(step, SECOND / (signal?.rate || 1))
}

const LAP = 'lap'

export function lapSpan(lap: Lap): Span {
  return {
    id: `lap-${lap.number}`,
    label: `Lap ${lap.number}`,
    t0: lap.t0,
    t1: lap.t1,
    offset: 0,
    origin: { producer: LAP },
  }
}

export const comparedLaps = (view: ViewState) => view.spans.filter((s) => s.origin.producer === LAP)

export function compareLaps(laps: Lap[]): Intent {
  return laps.length ? { type: 'setSpans', spans: laps.slice(0, MAX_SPANS).map(lapSpan) } : { type: 'reset' }
}

// Adds a lap to the comparison or takes it out. The first lap is the reference,
// so the others keep their order and colors.
export function toggleLap(view: ViewState, lap: Lap): Intent | null {
  const compared = comparedLaps(view)
  const span = lapSpan(lap)
  if (compared.some((s) => s.id === span.id)) {
    const rest = compared.filter((s) => s.id !== span.id)
    return rest.length ? { type: 'setSpans', spans: rest } : { type: 'reset' }
  }
  return compared.length < MAX_SPANS ? { type: 'setSpans', spans: [...compared, span] } : null
}
