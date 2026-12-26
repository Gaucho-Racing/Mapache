import { useEffect, useSyncExternalStore } from 'react'

// A source returns the wall-clock time it is showing, 'hold' while it catches
// up (buffering or seeking), or null when it can't drive the clock right now.
export type ClockSource = () => number | 'hold' | null

export const playbackRates = [1, 2, 4, 10, 30, 60] as const
export type PlaybackRate = (typeof playbackRates)[number]

// Above this rate video stops playing itself and follows the clock by seeking.
export const maxVideoRate = 4

// Playback is the one clock a session page shares: the map, the timeline,
// charts and video all read the playhead from it and seek through it.
export class Playback {
  time: number
  playing = false
  rate: PlaybackRate = 1
  hover: number | null = null
  // Incremented on every seek, so a playing video can tell a jump from its own progress.
  seeks = 0
  source: ClockSource | null = null
  min: number
  max: number
  private listeners = new Set<() => void>()

  constructor(min: number, max: number, time: number) {
    this.min = min
    this.max = max
    this.time = this.clamp(time)
  }

  subscribe = (listener: () => void) => {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  private emit() {
    for (const listener of this.listeners) listener()
  }

  private clamp(ms: number) {
    return Math.min(this.max, Math.max(this.min, ms))
  }

  setBounds(min: number, max: number) {
    if (min === this.min && max === this.max) return
    this.min = min
    this.max = max
    this.time = this.clamp(this.time)
    this.emit()
  }

  seek(ms: number) {
    this.time = this.clamp(ms)
    this.seeks++
    this.emit()
  }

  advance(ms: number) {
    this.time = this.clamp(ms)
    this.emit()
  }

  setPlaying(playing: boolean) {
    if (this.playing === playing) return
    this.playing = playing
    this.emit()
  }

  toggle(restartAt: number) {
    if (!this.playing && this.time >= this.max) this.seek(restartAt)
    this.setPlaying(!this.playing)
  }

  setRate(rate: PlaybackRate) {
    this.rate = rate
    this.emit()
  }

  setSource(source: ClockSource) {
    this.source = source
  }

  clearSource(source: ClockSource) {
    if (this.source === source) this.source = null
  }

  setHover(ms: number | null) {
    if (this.hover === ms) return
    this.hover = ms
    this.emit()
  }
}

// usePlayback rerenders only when the selected value changes, so components
// that need a coarse view of the clock don't render every frame.
export function usePlayback<T extends string | number | boolean | null>(
  playback: Playback,
  select: (p: Playback) => T,
): T {
  return useSyncExternalStore(playback.subscribe, () => select(playback))
}

export function usePlaybackClock(playback: Playback) {
  const playing = usePlayback(playback, (p) => p.playing)
  useEffect(() => {
    if (!playing) return
    let frame = 0
    let previous = performance.now()
    const tick = (now: number) => {
      const elapsed = now - previous
      previous = now
      const shown = playback.source?.() ?? null
      if (typeof shown === 'number') playback.advance(shown)
      else if (shown === null) {
        const next = playback.time + elapsed * playback.rate
        playback.advance(next)
        if (next >= playback.max) {
          playback.setPlaying(false)
          return
        }
      }
      frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(frame)
  }, [playback, playing])
}
