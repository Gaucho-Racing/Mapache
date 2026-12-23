import {
  createContext,
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useSyncExternalStore,
  type RefObject,
} from 'react'
import {
  carryX,
  extent,
  fromTime,
  isFast,
  reduce,
  reduceFast,
  spanCovering,
  spanEnd,
  type FastState,
  type Intent,
  type Micros,
  type ViewState,
} from './view'

// What a widget draws on each frame: the cursor when someone is pointing,
// otherwise the playhead.
export type Frame = { at: number; cursor: number | null; playhead: number; playing: boolean; rate: number }

type FrameCallback = (frame: Frame) => void

const nowMicros = () => Date.now() * 1000

export class ViewStore {
  private slow: ViewState
  private fast: FastState
  private readonly listeners = new Set<() => void>()
  private readonly frameCallbacks = new Set<FrameCallback>()
  private raf: number | null = null
  private lastTick: number | null = null
  private dirty = true
  private readonly now: () => Micros

  constructor(initial: ViewState, now: () => Micros = nowMicros) {
    this.slow = initial
    this.now = now
    this.fast = { cursor: null, playhead: initial.view[0], playing: false, rate: 1 }
  }

  getState = (): ViewState => this.slow

  // For handlers that act on where the playhead is now. Drawing uses useFrame.
  getFast = (): FastState => this.fast

  subscribe = (listener: () => void) => {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  dispatch = (intent: Intent) => {
    const now = this.now()
    if (isFast(intent)) {
      this.fast = reduceFast(this.fast, intent, extent(this.slow, now), this.slow.view)
      if (intent.type === 'play') this.lastTick = null
      if (intent.type === 'play' || intent.type === 'seek') this.keepPlayheadVisible()
      this.markDirty()
      return
    }
    this.commit(reduce(this.slow, intent, now))
    if (intent.type === 'focus') {
      const t0 = Math.max(intent.t0, this.slow.session.t0)
      const t1 = Math.min(intent.t1, spanEnd(this.slow.session, now))
      const span = spanCovering(this.slow.spans, t0, t1, now)
      if (span) this.dispatch({ type: 'seek', x: fromTime(this.slow, span, t0) })
    }
  }

  // Data is only loaded for the visible window, so the playhead never leaves it.
  private commit(next: ViewState) {
    const prev = this.slow
    if (next === prev) return
    this.slow = next
    const carried = carryX(prev, next, this.fast.playhead)
    const [a, b] = next.view
    const { cursor } = this.fast
    const sameAxis = next.domain === prev.domain
    this.fast = {
      ...this.fast,
      playhead: carried < a || carried > b ? a : carried,
      cursor: sameAxis && cursor !== null && cursor >= a && cursor <= b ? cursor : null,
    }
    this.markDirty()
    this.listeners.forEach((l) => l())
  }

  // Turns the page instead of scrolling, so playback only loads data once per page.
  private keepPlayheadVisible() {
    const { playhead } = this.fast
    const [a, b] = this.slow.view
    if (playhead >= a && playhead <= b) return
    const start = playhead - (b - a) * 0.05
    const next = reduce(this.slow, { type: 'setView', view: [start, start + b - a] }, this.now())
    if (next === this.slow) return
    this.slow = next
    this.fast = { ...this.fast, cursor: null }
    this.listeners.forEach((l) => l())
  }

  onFrame(callback: FrameCallback) {
    this.frameCallbacks.add(callback)
    this.markDirty()
    return () => {
      this.frameCallbacks.delete(callback)
    }
  }

  dispose() {
    if (this.raf !== null) cancelAnimationFrame(this.raf)
    this.raf = null
    this.frameCallbacks.clear()
    this.listeners.clear()
  }

  private markDirty() {
    this.dirty = true
    if (this.raf === null && this.frameCallbacks.size > 0) this.raf = requestAnimationFrame(this.tick)
  }

  // Many pointer events in one frame cost one draw: only the last value is seen.
  private tick = (timestamp: number) => {
    this.raf = null
    if (this.fast.playing) {
      const [, end] = extent(this.slow, this.now())
      // A background tab stops ticking; resume from where it was instead of jumping ahead.
      const wall = this.lastTick === null ? 0 : Math.min(timestamp - this.lastTick, 250)
      const elapsed = wall * 1000 * this.fast.rate
      const playhead = Math.min(this.fast.playhead + elapsed, end)
      this.fast = { ...this.fast, playhead, playing: playhead < end }
      this.lastTick = timestamp
      this.keepPlayheadVisible()
      this.dirty = true
    }
    if (!this.dirty) return
    this.dirty = false
    const { cursor, playhead, playing, rate } = this.fast
    const frame: Frame = { at: cursor ?? playhead, cursor, playhead, playing, rate }
    for (const callback of this.frameCallbacks) {
      try {
        callback(frame)
      } catch (error) {
        // One widget that cannot draw must not stop the others or playback.
        console.error('dashboard frame callback failed', error)
        this.frameCallbacks.delete(callback)
      }
    }
    if (playing && this.raf === null) this.raf = requestAnimationFrame(this.tick)
  }
}

export const ViewStoreContext = createContext<ViewStore | null>(null)

export function useViewStore() {
  const store = useContext(ViewStoreContext)
  if (!store) throw new Error('useViewStore must be used inside a dashboard runtime')
  return store
}

// useView re-renders only when the selected slice changes by isEqual.
export function useView<T>(selector: (state: ViewState) => T, isEqual: (a: T, b: T) => boolean = Object.is): T {
  const store = useViewStore()
  const cache = useRef<{ state: ViewState; value: T } | null>(null)
  const getSnapshot = () => {
    const state = store.getState()
    const cached = cache.current
    if (cached && cached.state === state) return cached.value
    const value = selector(state)
    if (cached && isEqual(cached.value, value)) {
      cache.current = { state, value: cached.value }
      return cached.value
    }
    cache.current = { state, value }
    return value
  }
  return useSyncExternalStore(store.subscribe, getSnapshot)
}

// useFrame runs callback once per frame with no React render, and again after
// each render so new data shows at a cursor that has not moved. With a ref, it
// is skipped while that element is scrolled out of view.
export function useFrame(callback: FrameCallback, visibleRef?: RefObject<Element | null>) {
  const store = useViewStore()
  const latest = useRef(callback)
  const last = useRef<Frame | null>(null)
  useLayoutEffect(() => {
    latest.current = callback
    if (last.current) callback(last.current)
  })
  useEffect(() => {
    let visible = true
    const el = visibleRef?.current
    const observer =
      el &&
      new IntersectionObserver(([entry]) => {
        visible = entry.isIntersecting
        if (visible && last.current) latest.current(last.current)
      })
    if (el && observer) observer.observe(el)
    const stop = store.onFrame((frame) => {
      last.current = frame
      if (visible) latest.current(frame)
    })
    return () => {
      stop()
      observer?.disconnect()
    }
  }, [store, visibleRef])
}
