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
  // Most segments downloaded at once, reached one finished segment at a time.
  parallel: number
}

export type Download = {
  key: string
  // The segment's number as the phone uploaded it, or null for the init segment.
  seq: number | null
  // The rendition it belongs to, such as 720p, or original.
  variant: string
  // Where the segment sits in the video, when the playlist names it.
  span: TimeRange | null
  received: number
  total: number | null
  state: 'downloading' | 'done' | 'failed'
  startedAt: number
  // Milliseconds from the request to the response headers.
  firstByteMs: number | null
  // Bytes per second since the first byte.
  speed: number | null
}

export type PrefetchStatus = {
  ranges: TimeRange[]
  bytes: number
  // In-flight downloads first, then the most recent finished ones.
  downloads: Download[]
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
  progress: Download
}

const retryAfterMs = 5000

const seqOf = (key: string) => {
  const match = /\/(?:segments|renditions\/[^/]+)\/(\d+)\.[^/]+$/.exec(key)
  return match ? Number(match[1]) : null
}
const variantOf = (key: string) => /\/renditions\/([^/]+)\//.exec(key)?.[1] ?? 'original'

// How long a quiet spell between chunks can be and still count as the
// connection being busy, rather than waiting on a server or idle.
const busyGapMs = 1000
// Throughput forgets older chunks by half over this much busy time.
const throughputHalfLifeMs = 5000
const recentDownloads = 6
// With less than this buffered past the playhead, playback is about to stall,
// so the segment it needs next downloads alone.
const urgentAheadS = 2
const progressIntervalMs = 100

function speedOf(d: Download, now: number): number | null {
  if (d.firstByteMs == null) return null
  const seconds = (now - d.startedAt - d.firstByteMs) / 1000
  return seconds > 0 ? d.received / seconds : null
}

// Reads the body as it arrives so progress can be reported, into one buffer
// when the size is known up front.
async function readBody(response: Response, onChunk: (received: number) => void): Promise<ArrayBuffer> {
  const total = Number(response.headers.get('Content-Length')) || 0
  if (!response.body) return response.arrayBuffer()
  const reader = response.body.getReader()
  const chunks: Uint8Array[] = []
  const whole = total > 0 ? new Uint8Array(total) : null
  let received = 0
  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    if (whole && received + value.byteLength <= total) whole.set(value, received)
    else chunks.push(value)
    received += value.byteLength
    onChunk(received)
  }
  if (whole && chunks.length === 0 && received === total) return whole.buffer
  const out = new Uint8Array(received)
  let offset = 0
  if (whole) {
    const head = Math.min(received, total)
    out.set(whole.subarray(0, head))
    offset = head
  }
  for (const chunk of chunks) {
    out.set(chunk, offset)
    offset += chunk.byteLength
  }
  return out.buffer
}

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
  // Only the segment at the playhead downloads until it lands, so playback
  // starts with the whole connection behind it.
  private focusing = true
  private slots = 1
  private destroyed = false
  private finished: Download[] = []
  private progressTimer: number | undefined
  private meteredBytes = 0
  private busyMs = 0
  private lastChunkAt: number | null = null

  private readonly options: PrefetchOptions
  private readonly onChange: (status: PrefetchStatus) => void

  constructor(options: PrefetchOptions, onChange: (status: PrefetchStatus) => void) {
    this.options = options
    this.onChange = onChange
  }

  setFragments(fragments: Fragment[]) {
    this.fragments = fragments.filter((f) => !f.gap)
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
    this.position = seconds
    const target = this.window().at(0)
    if (target && !this.isReady(target)) {
      this.focusing = true
      this.slots = 1
    }
    this.schedule()
  }

  private isBuffered(fragment: Fragment) {
    const end = fragment.start + fragment.duration
    return this.buffered.some(([from, to]) => from <= fragment.start + 0.05 && to >= end - 0.05)
  }

  private isReady(fragment: Fragment) {
    const key = keyOf(fragment.url)
    return this.delivered.has(key) || this.entries.get(key)?.done === true || this.isBuffered(fragment)
  }

  private hasJustFailed(key: string) {
    return Date.now() - (this.failed.get(key) ?? 0) < retryAfterMs
  }

  /**
   * Bytes per second across every download at once, while any are running.
   * Downloads run in parallel, so one segment's own speed undersells the
   * connection.
   */
  throughput(): number | null {
    return this.busyMs >= 250 ? (this.meteredBytes * 1000) / this.busyMs : null
  }

  private meter(bytes: number) {
    const now = performance.now()
    const gap = this.lastChunkAt === null ? 0 : now - this.lastChunkAt
    this.lastChunkAt = now
    const busy = gap <= busyGapMs ? gap : 0
    const decay = Math.pow(0.5, busy / throughputHalfLifeMs)
    this.meteredBytes = this.meteredBytes * decay + bytes
    this.busyMs = this.busyMs * decay + busy
  }

  /** Waits for the segment, downloading it now if it is not already on its way. */
  take(url: string): {
    data: Promise<ArrayBuffer>
    progress: Download
    release: (delivered: boolean) => void
  } {
    const key = keyOf(url)
    const entry = this.entries.get(key) ?? this.start(key, url)
    entry.waiters++
    let released = false
    return {
      data: entry.promise,
      progress: entry.progress,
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
    window.clearTimeout(this.progressTimer)
    for (const entry of this.entries.values()) entry.controller.abort()
    this.entries.clear()
  }

  private start(key: string, url: string): Entry {
    const controller = new AbortController()
    const fragment = this.fragments.find((f) => keyOf(f.url) === key)
    const progress: Download = {
      key,
      seq: seqOf(key),
      variant: variantOf(key),
      span: fragment ? [fragment.start, fragment.start + fragment.duration] : null,
      received: 0,
      total: null,
      state: 'downloading',
      startedAt: performance.now(),
      firstByteMs: null,
      speed: null,
    }
    const entry: Entry = {
      controller,
      bytes: 0,
      done: false,
      waiters: 0,
      progress,
      promise: Promise.resolve(new ArrayBuffer(0)),
    }
    entry.promise = fetch(url, { signal: controller.signal })
      .then(async (response) => {
        if (!response.ok) throw new HttpError(response.status)
        progress.firstByteMs = performance.now() - progress.startedAt
        progress.total = Number(response.headers.get('Content-Length')) || null
        this.notify()
        const data = await readBody(response, (received) => {
          this.meter(received - progress.received)
          progress.received = received
          this.notifySoon()
        })
        progress.received = data.byteLength
        progress.speed = speedOf(progress, performance.now())
        progress.state = 'done'
        this.finish(progress)
        entry.bytes = data.byteLength
        entry.done = true
        this.failed.delete(key)
        if (fragment) this.slots = Math.min(this.options.parallel, this.slots + 1)
        this.notify()
        this.schedule()
        return data
      })
      .catch((error: unknown) => {
        if (this.entries.get(key) === entry) this.entries.delete(key)
        if (!controller.signal.aborted) {
          this.failed.set(key, Date.now())
          progress.state = 'failed'
          this.finish(progress)
        }
        this.notify()
        this.schedule()
        throw error
      })
    // Background downloads nobody waits on must not surface as unhandled.
    entry.promise.catch(() => {})
    this.entries.set(key, entry)
    return entry
  }

  private bufferedAhead() {
    const range = this.buffered.find(([from, to]) => from <= this.position + 0.1 && this.position < to)
    return range ? range[1] - this.position : 0
  }

  private window(): Fragment[] {
    const end = this.position + this.options.ahead
    return this.fragments.filter((f) => f.start + f.duration > this.position && f.start < end)
  }

  private schedule() {
    if (this.destroyed) return
    const wanted = this.window()
    const target = wanted.at(0)
    if (target && (this.isReady(target) || this.hasJustFailed(keyOf(target.url)))) this.focusing = false
    const urgent = this.bufferedAhead() < urgentAheadS ? wanted.find((f) => !this.isReady(f)) : undefined
    if (urgent) this.slots = 1
    const focused = urgent ? [urgent] : this.focusing ? wanted.slice(0, 1) : wanted
    const keep = new Set(wanted.map((f) => keyOf(f.url)))
    const downloadable = new Set(focused.map((f) => keyOf(f.url)))
    let changed = false
    for (const [key, entry] of this.entries) {
      if (entry.waiters > 0 || (entry.done ? keep : downloadable).has(key)) continue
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
    for (const fragment of focused) {
      if (!urgent && !this.focusing && (inFlight >= this.slots || held >= this.options.maxBytes)) break
      const key = keyOf(fragment.url)
      if (this.entries.has(key) || this.isReady(fragment) || this.hasJustFailed(key)) continue
      this.start(key, fragment.url)
      inFlight++
    }
    if (changed) this.notify()
  }

  private finish(download: Download) {
    this.finished = [download, ...this.finished.filter((d) => d.key !== download.key)].slice(0, recentDownloads)
  }

  // Progress arrives per network chunk, so it is reported a few times a second.
  private notifySoon() {
    if (this.progressTimer !== undefined) return
    this.progressTimer = window.setTimeout(() => {
      this.progressTimer = undefined
      if (!this.destroyed) this.notify()
    }, progressIntervalMs)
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
    const now = performance.now()
    const active = [...this.entries.values()]
      .filter((e) => !e.done)
      .map((e) => ({ ...e.progress, speed: speedOf(e.progress, now) }))
    const downloading = new Set(active.map((d) => d.key))
    const downloads = [...active, ...this.finished.filter((d) => !downloading.has(d.key))]
    this.onChange({ ranges, bytes, downloads })
  }
}

/**
 * An hls.js fragment loader that serves every segment through the prefetcher.
 *
 * hls.js picks qualities from how long each segment took to load, but a
 * prefetched one arrives instantly. Each segment is reported as taking as
 * long as the connection's measured throughput would need for it, so
 * automatic quality follows the connection rather than the cache.
 */
export function prefetchingLoader(prefetcher: SegmentPrefetcher): FragmentLoaderConstructor {
  return class PrefetchingLoader implements Loader<FragmentLoaderContext> {
    context: FragmentLoaderContext | null = null
    stats = new LoadStats()
    private callbacks: LoaderCallbacks<FragmentLoaderContext> | null = null
    private release: ((delivered: boolean) => void) | null = null
    private timer: number | undefined
    private progressTimer: number | undefined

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
      const { data, progress, release } = prefetcher.take(context.url)
      this.release = release
      // hls.js watches a slow segment's progress to decide whether to drop
      // to a lower quality before it stalls.
      this.progressTimer = window.setInterval(() => {
        stats.loaded = progress.received
        if (progress.total) stats.total = progress.total
        if (progress.received > 0 && !stats.loading.first) stats.loading.first = performance.now()
      }, 100)
      data.then(
        (buffer) => {
          const cb = this.settle(true)
          if (!cb) return
          const now = performance.now()
          const ttfb = progress.firstByteMs ?? 0
          const throughput = prefetcher.throughput() ?? progress.speed
          const transferMs = throughput ? (buffer.byteLength * 1000) / throughput : now - stats.loading.start
          stats.loading.start = now - ttfb - transferMs
          stats.loading.first = stats.loading.start + ttfb
          stats.loading.end = now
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
      window.clearInterval(this.progressTimer)
      this.release?.(delivered && cb != null)
      this.release = null
      return cb
    }
  }
}
