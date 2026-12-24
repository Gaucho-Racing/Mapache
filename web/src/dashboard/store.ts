import { createContext, useContext, useEffect, useRef, useSyncExternalStore, type RefObject } from 'react'
import {
  convertX,
  extent,
  isFast,
  reduce,
  reduceFast,
  type FastState,
  type Intent,
  type Micros,
  type ViewState,
} from './view'

// What a widget draws on each frame: the cursor when someone is pointing,
// otherwise the playhead.
export type Frame = { at: number; cursor: number | null; playhead: number; playing: boolean }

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

  subscribe = (listener: () => void) => {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  dispatch = (intent: Intent) => {
    if (isFast(intent)) {
      this.fast = reduceFast(this.fast, intent, extent(this.slow, this.now()))
      if (intent.type === 'play') this.lastTick = null
      this.markDirty()
      return
    }
    const prev = this.slow
    const next = reduce(prev, intent, this.now())
    if (next === prev) return
    if (next.domain !== prev.domain) {
      const convert = (x: number) => convertX(prev.spans, prev.domain, next.domain, x)
      this.fast = {
        ...this.fast,
        playhead: convert(this.fast.playhead),
        cursor: this.fast.cursor === null ? null : convert(this.fast.cursor),
      }
      this.markDirty()
    }
    this.slow = next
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
      const elapsed = this.lastTick === null ? 0 : (timestamp - this.lastTick) * 1000 * this.fast.rate
      const playhead = Math.min(this.fast.playhead + elapsed, end)
      this.fast = { ...this.fast, playhead, playing: playhead < end }
      this.lastTick = timestamp
      this.dirty = true
    }
    if (!this.dirty) return
    this.dirty = false
    const { cursor, playhead, playing } = this.fast
    const frame: Frame = { at: cursor ?? playhead, cursor, playhead, playing }
    this.frameCallbacks.forEach((cb) => cb(frame))
    if (playing) this.raf = requestAnimationFrame(this.tick)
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

// useFrame runs callback once per frame with no React render. With a ref, it
// is skipped while that element is scrolled out of view.
export function useFrame(callback: FrameCallback, visibleRef?: RefObject<Element | null>) {
  const store = useViewStore()
  const latest = useRef(callback)
  useEffect(() => {
    latest.current = callback
  })
  useEffect(() => {
    let visible = true
    let last: Frame | null = null
    const el = visibleRef?.current
    const observer =
      el &&
      new IntersectionObserver(([entry]) => {
        visible = entry.isIntersecting
        if (visible && last) latest.current(last)
      })
    if (el && observer) observer.observe(el)
    const stop = store.onFrame((frame) => {
      last = frame
      if (visible) latest.current(frame)
    })
    return () => {
      stop()
      observer?.disconnect()
    }
  }, [store, visibleRef])
}
