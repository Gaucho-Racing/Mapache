import { createContext, useContext, useSyncExternalStore } from 'react'

export type CursorState = {
  hover: number | null
  playhead: number | null
  playing: boolean
  speed: number
}

export type CursorStore = {
  get: () => CursorState
  set: (patch: Partial<CursorState>) => void
  subscribe: (listener: () => void) => () => void
}

// createCursor holds the dashboard's shared time cursor outside React state,
// so a moving pointer or a running replay re-renders only the components that
// draw the cursor, not every widget's queries.
export function createCursor(): CursorStore {
  let state: CursorState = { hover: null, playhead: null, playing: false, speed: 10 }
  const listeners = new Set<() => void>()
  return {
    get: () => state,
    set: (patch) => {
      state = { ...state, ...patch }
      for (const l of listeners) l()
    },
    subscribe: (listener) => {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
  }
}

export const CursorContext = createContext<CursorStore | null>(null)

const noop = () => () => {}
const empty: CursorState = { hover: null, playhead: null, playing: false, speed: 10 }
const getEmpty = () => empty

export function useCursorState(): [CursorState, CursorStore | null] {
  const store = useContext(CursorContext)
  const state = useSyncExternalStore(store?.subscribe ?? noop, store?.get ?? getEmpty)
  return [state, store]
}

export const cursorTime = (s: CursorState) => (s.playing ? s.playhead : (s.hover ?? s.playhead))

export function useCursorTime(): [number | null, CursorStore | null] {
  const [state, store] = useCursorState()
  return [cursorTime(state), store]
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
