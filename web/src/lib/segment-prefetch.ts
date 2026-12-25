import {
  LoadStats,
  type Fragment,
  type FragmentLoaderConstructor,
  type FragmentLoaderContext,
  type Loader,
  type LoaderCallbacks,
  type LoaderConfiguration,
} from 'hls.js'
import type { TimeRange } from '@/components/video/player-controls'

export type PrefetchOptions = {
  // Seconds of footage past the playhead to keep downloaded.
  ahead: number
  // Bytes held in memory waiting for the player, across every segment.
  maxBytes: number
  // Segments downloaded at once.
  parallel: number
}

export type PrefetchStatus = {
  ranges: TimeRange[]
  bytes: number
}

class HttpError extends Error {
  readonly status: number

  constructor(status: number) {
    super(`storage answered ${status}`)
    this.status = status
  }
}

type Entry = {
  promise: Promise<ArrayBuffer>
  controller: AbortController
  bytes: number
  done: boolean
  waiters: number
}

const retryAfterMs = 5000

// Segments are presigned, so their query strings change every time the
// playlist is reloaded; the path alone names the segment.
const keyOf = (url: string) => new URL(url, window.location.href).pathname

/**
 * Downloads segments ahead of the playhead in parallel and holds them until
 * hls.js asks for them, since hls.js itself fetches one segment at a time and
 * stops at its buffer target.
 */
export class SegmentPrefetcher {
  private entries = new Map<string, Entry>()
  private delivered = new Set<string>()
  private failed = new Map<string, number>()
  private fragments: Fragment[] = []
  private buffered: TimeRange[] = []
  private position = 0
  private destroyed = false

  private readonly options: PrefetchOptions
  private readonly onChange: (status: PrefetchStatus) => void

  constructor(options: PrefetchOptions, onChange: (status: PrefetchStatus) => void) {
    this.options = options
    this.onChange = onChange
  }

  setFragments(fragments: Fragment[]) {
    this.fragments = fragments
    this.schedule()
  }

  setPosition(seconds: number) {
    this.position = seconds
    this.schedule()
  }

  /** What the media element holds, which never needs downloading again. */
  setBuffered(ranges: TimeRange[]) {
    this.buffered = ranges
    this.schedule()
  }

  /** After a seek the player may have dropped what it was handed, so only trust the buffer. */
  seeked(seconds: number) {
    this.delivered.clear()
    this.setPosition(seconds)
  }

  private isBuffered(fragment: Fragment) {
    const end = fragment.start + fragment.duration
    return this.buffered.some(([from, to]) => from <= fragment.start + 0.05 && to >= end - 0.05)
  }

  /** Waits for the segment, downloading it now if it is not already on its way. */
  take(url: string): { data: Promise<ArrayBuffer>; release: (delivered: boolean) => void } {
    const key = keyOf(url)
    const entry = this.entries.get(key) ?? this.start(key, url)
    entry.waiters++
    let released = false
    return {
      data: entry.promise,
      release: (delivered) => {
        if (released) return
        released = true
        entry.waiters--
        if (delivered && this.entries.get(key) === entry) {
          this.entries.delete(key)
          this.delivered.add(key)
          this.notify()
        }
        this.schedule()
      },
    }
  }

  destroy() {
    this.destroyed = true
    for (const entry of this.entries.values()) entry.controller.abort()
    this.entries.clear()
  }

  private start(key: string, url: string): Entry {
    const controller = new AbortController()
    const entry: Entry = { controller, bytes: 0, done: false, waiters: 0, promise: Promise.resolve(new ArrayBuffer(0)) }
    entry.promise = fetch(url, { signal: controller.signal })
      .then(async (response) => {
        if (!response.ok) throw new HttpError(response.status)
        const data = await response.arrayBuffer()
        entry.bytes = data.byteLength
        entry.done = true
        this.failed.delete(key)
        this.notify()
        this.schedule()
        return data
      })
      .catch((error: unknown) => {
        if (this.entries.get(key) === entry) this.entries.delete(key)
        if (!controller.signal.aborted) this.failed.set(key, Date.now())
        this.schedule()
        throw error
      })
    // Background downloads nobody waits on must not surface as unhandled.
    entry.promise.catch(() => {})
    this.entries.set(key, entry)
    return entry
  }

  private window(): Fragment[] {
    const end = this.position + this.options.ahead
    return this.fragments.filter((f) => f.start + f.duration > this.position && f.start < end)
  }

  private schedule() {
    if (this.destroyed) return
    const wanted = this.window()
    const keep = new Set(wanted.map((f) => keyOf(f.url)))
    let changed = false
    for (const [key, entry] of this.entries) {
      if (keep.has(key) || entry.waiters > 0) continue
      entry.controller.abort()
      this.entries.delete(key)
      changed = true
    }

    let inFlight = 0
    let held = 0
    for (const entry of this.entries.values()) {
      if (entry.done) held += entry.bytes
      else inFlight++
    }
    const now = Date.now()
    for (const fragment of wanted) {
      if (inFlight >= this.options.parallel || held >= this.options.maxBytes) break
      const key = keyOf(fragment.url)
      if (this.entries.has(key) || this.delivered.has(key) || this.isBuffered(fragment)) continue
      if (now - (this.failed.get(key) ?? 0) < retryAfterMs) continue
      this.start(key, fragment.url)
      inFlight++
    }
    if (changed) this.notify()
  }

  private notify() {
    const ranges: TimeRange[] = []
    let bytes = 0
    for (const fragment of this.fragments) {
      const entry = this.entries.get(keyOf(fragment.url))
      if (!entry?.done) continue
      bytes += entry.bytes
      const last = ranges.at(-1)
      const end = fragment.start + fragment.duration
      if (last && Math.abs(last[1] - fragment.start) < 0.05) last[1] = end
      else ranges.push([fragment.start, end])
    }
    this.onChange({ ranges, bytes })
  }
}

/** An hls.js fragment loader that serves every segment through the prefetcher. */
export function prefetchingLoader(prefetcher: SegmentPrefetcher): FragmentLoaderConstructor {
  return class PrefetchingLoader implements Loader<FragmentLoaderContext> {
    context: FragmentLoaderContext | null = null
    stats = new LoadStats()
    private callbacks: LoaderCallbacks<FragmentLoaderContext> | null = null
    private release: ((delivered: boolean) => void) | null = null
    private timer: number | undefined

    load(
      context: FragmentLoaderContext,
      config: LoaderConfiguration,
      callbacks: LoaderCallbacks<FragmentLoaderContext>,
    ) {
      this.context = context
      this.callbacks = callbacks
      const stats = this.stats
      stats.loading.start = performance.now()
      const timeout = config.loadPolicy.maxLoadTimeMs
      if (timeout > 0 && Number.isFinite(timeout)) {
        this.timer = window.setTimeout(() => this.settle(false)?.onTimeout(stats, context, null), timeout)
      }
      const { data, release } = prefetcher.take(context.url)
      this.release = release
      data.then(
        (buffer) => {
          const cb = this.settle(true)
          if (!cb) return
          stats.loading.first = stats.loading.end = performance.now()
          stats.loaded = stats.total = buffer.byteLength
          stats.chunkCount = 1
          cb.onSuccess({ url: context.url, data: buffer, code: 200 }, stats, context, null)
        },
        (error: unknown) => {
          const cb = this.settle(false)
          if (!cb) return
          const code = error instanceof HttpError ? error.status : 0
          cb.onError({ code, text: error instanceof Error ? error.message : String(error) }, context, null, stats)
        },
      )
    }

    abort() {
      const context = this.context
      const cb = this.settle(false)
      if (!cb || !context) return
      this.stats.aborted = true
      cb.onAbort?.(this.stats, context, null)
    }

    destroy() {
      this.settle(false)
      this.context = null
    }

    // Hands back the callbacks exactly once, whichever of success, failure,
    // timeout or abort comes first.
    private settle(delivered: boolean): LoaderCallbacks<FragmentLoaderContext> | null {
      const cb = this.callbacks
      this.callbacks = null
      window.clearTimeout(this.timer)
      this.release?.(delivered && cb != null)
      this.release = null
      return cb
    }
  }
}
