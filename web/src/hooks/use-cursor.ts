import { createContext, useContext, useRef, useSyncExternalStore } from 'react'

export type CursorState = {
  hover: number | null
  playhead: number | null
  playing: boolean
  speed: number
  follow: Follow | null
}

// Follow makes a replay behave like live data: widgets evaluate their queries
// over [playhead - before, playhead], and charts leave after of empty axis
// ahead of the playhead.
export type Follow = { before: number; after: number }

export type CursorStore = {
  get: () => CursorState
  set: (patch: Partial<CursorState>) => void
  subscribe: (listener: () => void) => () => void
}

// createCursor holds the dashboard's shared time cursor outside React state,
// so a moving pointer or a running replay re-renders only the components that
// draw the cursor, not every widget's queries. Pointers report far more often
// than the screen refreshes, so hover-only changes notify once per frame.
export function createCursor(): CursorStore {
  let state: CursorState = { hover: null, playhead: null, playing: false, speed: 10, follow: null }
  const listeners = new Set<() => void>()
  let frame = 0
  const notify = () => {
    cancelAnimationFrame(frame)
    frame = 0
    for (const l of listeners) l()
  }
  return {
    get: () => state,
    set: (patch) => {
      state = { ...state, ...patch }
      const hoverOnly = Object.keys(patch).every((k) => k === 'hover')
      if (!hoverOnly) notify()
      else if (!frame) frame = requestAnimationFrame(notify)
    },
    subscribe: (listener) => {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
  }
}

export const CursorContext = createContext<CursorStore | null>(null)

const noop = () => () => {}
const empty: CursorState = { hover: null, playhead: null, playing: false, speed: 10, follow: null }
const getEmpty = () => empty

export function useCursorState(): [CursorState, CursorStore | null] {
  const store = useContext(CursorContext)
  const state = useSyncExternalStore(store?.subscribe ?? noop, store?.get ?? getEmpty)
  return [state, store]
}

// useCursorSelector re-renders only when the selected slice changes, so a
// widget that shows a summary as of the playhead skips the frames where the
// playhead stays inside the same bucket.
export function useCursorSelector<T>(select: (s: CursorState) => T, equal: (a: T, b: T) => boolean = Object.is): T {
  const store = useContext(CursorContext)
  const last = useRef<{ value: T } | null>(null)
  const snapshot = () => {
    const value = select(store?.get() ?? empty)
    if (last.current && equal(last.current.value, value)) return last.current.value
    last.current = { value }
    return value
  }
  return useSyncExternalStore(store?.subscribe ?? noop, snapshot)
}

export const useCursorStore = () => useContext(CursorContext)

export const cursorTime = (s: CursorState) => s.hover

export function followWindow(s: CursorState): [number, number] | null {
  if (s.playhead === null || s.follow === null) return null
  return [s.playhead - s.follow.before, s.playhead + s.follow.after]
}

export function nearestIndex(xs: number[], t: number, stepMs: number) {
  if (xs.length === 0 || t < xs[0] - stepMs || t > xs[xs.length - 1] + stepMs) return null
  let lo = 0
  let hi = xs.length - 1
  while (hi - lo > 1) {
    const mid = (lo + hi) >> 1
    if (xs[mid] <= t) lo = mid
    else hi = mid
  }
  return t - xs[lo] <= xs[hi] - t ? lo : hi
}
