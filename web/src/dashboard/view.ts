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

// Spans overlay each other, and each gets its own series color.
export const MAX_SPANS = 4

export type ViewState = {
  v: 1
  // The whole recording: what laps and events come from, and what reset returns to.
  session: Span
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
  // Zooms to a stretch of time, leaving a comparison that does not cover it.
  | { type: 'focus'; t0: Micros; t1: Micros; select?: boolean }
  | { type: 'reset' }
  | { type: 'restore'; state: ViewState }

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

// One span is read against the clock; several are lined up from their starts.
export function initialState(session: Span, now: Micros, spans: Span[] = [session]): ViewState {
  if (!validSpans([session]) || !validSpans(spans))
    throw new Error(`a view needs one to ${MAX_SPANS} spans that end after they start`)
  const domain: DomainId = spans.length === 1 ? 'time' : 'elapsed'
  return { v: 1, session, spans, domain, view: extent({ domain, spans }, now), selection: [] }
}

function validSpans(spans: Span[]) {
  return (
    spans.length > 0 &&
    spans.length <= MAX_SPANS &&
    new Set(spans.map((s) => s.id)).size === spans.length &&
    spans.every((s) => Number.isFinite(s.t0) && (s.t1 === 'open' || s.t1 > s.t0))
  )
}

export function spanCovering(spans: Span[], t0: Micros, t1: Micros, now: Micros) {
  return spans.find((s) => t0 >= s.t0 && t1 <= spanEnd(s, now))
}

// Whether nothing has been zoomed, selected or compared.
export function isWholeSession(state: ViewState, now: Micros) {
  const [lo, hi] = extent({ domain: 'time', spans: [state.session] }, now)
  return (
    state.spans.length === 1 &&
    state.spans[0].id === state.session.id &&
    state.domain === 'time' &&
    state.selection.length === 0 &&
    state.view[0] === lo &&
    state.view[1] === hi
  )
}

const MIN_WINDOW = 10_000

function clampView([a, b]: Range, [lo, hi]: Range): Range {
  if (!Number.isFinite(a) || !Number.isFinite(b)) return [lo, hi]
  if (a > b) [a, b] = [b, a]
  const width = Math.min(Math.max(b - a, MIN_WINDOW), hi - lo)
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
function convertX(spans: Span[], from: DomainId, to: DomainId, x: number): number {
  return from === to ? x : rawX(to, spans[0], rawTime(from, spans[0], x))
}

// Where the moment shown at x in one state lands in another.
export function carryX(from: ViewState, to: ViewState, x: number): number {
  return rawX(to.domain, to.spans[0], rawTime(from.domain, from.spans[0], x))
}

// Whole seconds, so an open span asks for new data once a second rather than
// on every render.
const liveNow = () => Math.floor(Date.now() / 1000) * 1_000_000

export function sessionTimes(state: Pick<ViewState, 'session'>): Range {
  return [state.session.t0, spanEnd(state.session, liveNow())]
}

// The part of a span inside the visible window, never empty.
export function visibleTimes(state: ViewState, span: Span, now: Micros = liveNow()): Range {
  const end = spanEnd(span, now)
  const from = Math.min(Math.max(rawTime(state.domain, span, state.view[0]), span.t0), end - 1)
  const to = Math.min(Math.max(rawTime(state.domain, span, state.view[1]), from + 1), end)
  return [from, to]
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
      if (intent.ranges.length === 0 && state.selection.length === 0) return state
      return { ...state, selection: normalizeSelection(intent.ranges, extent(state, now)) }
    case 'setSpans': {
      if (!validSpans(intent.spans)) return state
      const related = intent.spans.some((s) => state.spans.some((old) => old.id === s.id))
      if (!related || intent.spans.length > 1 !== state.spans.length > 1)
        return initialState(state.session, now, intent.spans)
      const next = { ...state, spans: intent.spans }
      const bounds = extent(next, now)
      return { ...next, view: clampView(state.view, bounds), selection: normalizeSelection(state.selection, bounds) }
    }
    case 'focus': {
      const t0 = Math.max(intent.t0, state.session.t0)
      const t1 = Math.min(intent.t1, spanEnd(state.session, now))
      if (!(t1 > t0)) return state
      const span = spanCovering(state.spans, t0, t1, now)
      const base = span ? state : initialState(state.session, now)
      const range: Range = [fromTime(base, span ?? base.session, t0), fromTime(base, span ?? base.session, t1)]
      const pad = intent.select ? 2_000_000 : Math.max((t1 - t0) * 0.03, 500_000)
      const bounds = extent(base, now)
      return {
        ...base,
        view: clampView([range[0] - pad, range[1] + pad], bounds),
        selection: intent.select ? normalizeSelection([range], bounds) : [],
      }
    }
    case 'reset':
      return initialState(state.session, now)
    case 'restore':
      return intent.state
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

export function reduceFast(fast: FastState, intent: FastIntent, [lo, hi]: Range, view: Range = [lo, hi]): FastState {
  const clamp = (x: number) => Math.min(Math.max(x, lo), hi)
  switch (intent.type) {
    case 'hover':
      return { ...fast, cursor: intent.x !== null && intent.x >= view[0] && intent.x <= view[1] ? intent.x : null }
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

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const isRange = (v: unknown): v is Range => Array.isArray(v) && v.length === 2 && v.every(Number.isFinite)

function parseSpan(raw: unknown): Span | null {
  if (!isObject(raw) || typeof raw.id !== 'string' || typeof raw.label !== 'string') return null
  const { id, label, t0, t1, anchor, offset, origin } = raw
  if (!Number.isFinite(t0) || !(t1 === 'open' || Number.isFinite(t1)) || !Number.isFinite(offset)) return null
  if (anchor !== undefined && !Number.isFinite(anchor)) return null
  if (!isObject(origin) || typeof origin.producer !== 'string') return null
  return {
    id,
    label,
    t0: t0 as Micros,
    t1: t1 as Span['t1'],
    ...(anchor !== undefined && { anchor: anchor as Micros }),
    offset: offset as number,
    origin: {
      producer: origin.producer,
      ...(typeof origin.version === 'string' && { version: origin.version }),
    },
  }
}

// parseViewState checks state from a URL, a saved view or a share link. It is
// null when the state cannot be used, so callers fall back to the whole session.
export function parseViewState(raw: unknown, now: Micros): ViewState | null {
  if (!isObject(raw) || raw.v !== 1 || !Array.isArray(raw.spans)) return null
  const session = parseSpan(raw.session)
  const spans = raw.spans.map(parseSpan)
  if (!session || !validSpans([session]) || spans.includes(null) || !validSpans(spans as Span[])) return null
  if ((raw.domain !== 'time' && raw.domain !== 'elapsed') || !isRange(raw.view)) return null
  if (!Array.isArray(raw.selection) || !raw.selection.every(isRange)) return null
  const domain: DomainId = raw.domain
  const state = { v: 1 as const, session, spans: spans as Span[], domain }
  const bounds = extent(state, now)
  return { ...state, view: clampView(raw.view, bounds), selection: normalizeSelection(raw.selection, bounds) }
}
