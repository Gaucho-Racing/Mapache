// The view context every widget reads. Slow state starts queries and re-renders;
// fast state (cursor, playhead) reaches widgets once per frame and never does
// either. All times are microseconds, the signal clock.

export type Micros = number
export type Range = [number, number]

// What x means: absolute time, or time since each span's anchor.
export type DomainId = 'time' | 'elapsed'

export type Span = {
  id: string
  label: string
  t0: Micros
  t1: Micros | 'open'
  anchor?: Micros
  // Manual alignment nudge, in domain units.
  offset: number
  origin: { producer: string; version?: string }
}

export type ViewState = {
  v: 1
  spans: Span[]
  domain: DomainId
  view: Range
  selection: Range[]
}

export type FastState = {
  cursor: number | null
  playhead: number
  playing: boolean
  rate: number
}

export type SlowIntent =
  | { type: 'setView'; view: Range }
  | { type: 'select'; ranges: Range[] }
  | { type: 'setSpans'; spans: Span[] }
  | { type: 'setDomain'; domain: DomainId }

export type FastIntent =
  | { type: 'hover'; x: number | null }
  | { type: 'seek'; x: number }
  | { type: 'play' }
  | { type: 'pause' }
  | { type: 'setRate'; rate: number }

export type Intent = SlowIntent | FastIntent

const FAST = new Set<Intent['type']>(['hover', 'seek', 'play', 'pause', 'setRate'])

export function isFast(intent: Intent): intent is FastIntent {
  return FAST.has(intent.type)
}

export function spanEnd(span: Span, now: Micros): Micros {
  return span.t1 === 'open' ? now : span.t1
}

function rawTime(domain: DomainId, span: Span, x: number): Micros {
  const base = domain === 'elapsed' ? (span.anchor ?? span.t0) : 0
  return base + x - span.offset
}

function rawX(domain: DomainId, span: Span, t: Micros): number {
  const base = domain === 'elapsed' ? (span.anchor ?? span.t0) : 0
  return t - base + span.offset
}

// toTime is null outside the span, so widgets draw a gap there instead of
// borrowing another span's data.
export function toTime(state: ViewState, span: Span, x: number, now: Micros): Micros | null {
  const t = rawTime(state.domain, span, x)
  return t < span.t0 || t > spanEnd(span, now) ? null : t
}

export function fromTime(state: ViewState, span: Span, t: Micros): number {
  return rawX(state.domain, span, t)
}

export function extent(state: Pick<ViewState, 'domain' | 'spans'>, now: Micros): Range {
  let lo = Infinity
  let hi = -Infinity
  for (const span of state.spans) {
    lo = Math.min(lo, rawX(state.domain, span, span.t0))
    hi = Math.max(hi, rawX(state.domain, span, spanEnd(span, now)))
  }
  return [lo, hi]
}

export function initialState(spans: Span[], now: Micros): ViewState {
  if (!validSpans(spans)) throw new Error('a view needs at least one span that ends after it starts')
  const domain: DomainId = spans.length === 1 ? 'time' : 'elapsed'
  return { v: 1, spans, domain, view: extent({ domain, spans }, now), selection: [] }
}

function validSpans(spans: Span[]) {
  return spans.length > 0 && spans.every((s) => Number.isFinite(s.t0) && (s.t1 === 'open' || s.t1 > s.t0))
}

function clampView([a, b]: Range, [lo, hi]: Range): Range {
  if (!Number.isFinite(a) || !Number.isFinite(b)) return [lo, hi]
  if (a > b) [a, b] = [b, a]
  const width = Math.min(Math.max(b - a, 1), hi - lo)
  const start = Math.min(Math.max(a, lo), hi - width)
  return [start, start + width]
}

function normalizeSelection(ranges: Range[], [lo, hi]: Range): Range[] {
  const clamped = ranges
    .filter(([a, b]) => Number.isFinite(a) && Number.isFinite(b))
    .map(([a, b]): Range => [Math.max(Math.min(a, b), lo), Math.min(Math.max(a, b), hi)])
    .filter(([a, b]) => b > a)
    .sort((x, y) => x[0] - y[0])
  const merged: Range[] = []
  for (const r of clamped) {
    const last = merged.at(-1)
    if (last && r[0] <= last[1]) last[1] = Math.max(last[1], r[1])
    else merged.push([r[0], r[1]])
  }
  return merged
}

// Converts an x in one domain to another through the first span, which every
// span is drawn against when they overlay.
export function convertX(spans: Span[], from: DomainId, to: DomainId, x: number): number {
  return from === to ? x : rawX(to, spans[0], rawTime(from, spans[0], x))
}

// reduce applies one slow intent. It returns the same object when nothing
// changes, so subscribers can compare by reference.
export function reduce(state: ViewState, intent: SlowIntent, now: Micros): ViewState {
  switch (intent.type) {
    case 'setView': {
      const view = clampView(intent.view, extent(state, now))
      return view[0] === state.view[0] && view[1] === state.view[1] ? state : { ...state, view }
    }
    case 'select':
      return { ...state, selection: normalizeSelection(intent.ranges, extent(state, now)) }
    case 'setSpans': {
      if (!validSpans(intent.spans)) return state
      const next = { ...state, spans: intent.spans }
      const bounds = extent(next, now)
      return { ...next, view: clampView(state.view, bounds), selection: normalizeSelection(state.selection, bounds) }
    }
    case 'setDomain': {
      if (intent.domain === state.domain) return state
      const convert = (x: number) => convertX(state.spans, state.domain, intent.domain, x)
      const next = { ...state, domain: intent.domain }
      const bounds = extent(next, now)
      return {
        ...next,
        view: clampView([convert(state.view[0]), convert(state.view[1])], bounds),
        selection: normalizeSelection(
          state.selection.map(([a, b]): Range => [convert(a), convert(b)]),
          bounds,
        ),
      }
    }
  }
}

export function reduceFast(fast: FastState, intent: FastIntent, [lo, hi]: Range): FastState {
  const clamp = (x: number) => Math.min(Math.max(x, lo), hi)
  switch (intent.type) {
    case 'hover':
      return { ...fast, cursor: intent.x === null || !Number.isFinite(intent.x) ? null : clamp(intent.x) }
    case 'seek':
      return Number.isFinite(intent.x) ? { ...fast, playhead: clamp(intent.x) } : fast
    case 'play':
      return { ...fast, playing: true, playhead: fast.playhead >= hi ? lo : fast.playhead }
    case 'pause':
      return { ...fast, playing: false }
    case 'setRate':
      return Number.isFinite(intent.rate) && intent.rate > 0 ? { ...fast, rate: intent.rate } : fast
  }
}
