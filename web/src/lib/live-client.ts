import * as session from '@/lib/session'
import { vehicleQueryPath, type MetricQuery, type QueryProblem, type QueryStats } from '@/lib/query'

export type LiveLag = { device_ms: number; ingest_ms: number; engine_ms: number; late: number }

export type LiveFrame = {
  startMs: number
  stepMs: number
  series: { name: string; expr: string; values: number[] }[]
  lag: LiveLag | null
  stats: QueryStats | null
  warnings: string[]
}

export type LiveStatus = 'connecting' | 'live' | 'reconnecting' | 'failed'

export type LiveSpec = { queries: MetricQuery[]; window: string; interval?: string; points?: number }

export type LiveHandlers = {
  onFrame: (frame: LiveFrame) => void
  onStatus: (status: LiveStatus) => void
  onProblem: (problem: QueryProblem | null) => void
}

type FrameMessage = {
  type: 'snapshot' | 'update'
  id: string
  window_start_ms: number
  start_ms: number
  step_ms: number
  series: { name: string; expr: string; values: (number | null)[] }[]
  lag?: LiveLag
  stats?: QueryStats
  warnings?: string[]
}

type ServerMessage = { type: 'ready' } | ({ type: 'error'; id?: string } & QueryProblem) | FrameMessage

const reauthMs = 10 * 60_000
const maxPerConnection = 8
const idleCloseMs = 5_000

const numbers = (values: (number | null)[]) => values.map((v) => (v === null ? Number.NaN : v))

function snapshot(msg: FrameMessage): LiveFrame {
  return {
    startMs: msg.window_start_ms,
    stepMs: msg.step_ms,
    series: msg.series.map((s) => ({ name: s.name, expr: s.expr, values: numbers(s.values) })),
    lag: msg.lag ?? null,
    stats: msg.stats ?? null,
    warnings: msg.warnings ?? [],
  }
}

// applyUpdate slides the previous frame to the update's window and overwrites
// the tail the server says changed; the server never resends unchanged buckets.
function applyUpdate(prev: LiveFrame, msg: FrameMessage): LiveFrame {
  const shift = Math.round((msg.window_start_ms - prev.startMs) / msg.step_ms)
  const from = Math.round((msg.start_ms - msg.window_start_ms) / msg.step_ms)
  const series = prev.series.map((s) => {
    const n = s.values.length
    const next = new Array<number>(n)
    for (let i = 0; i < n; i++) {
      const j = i + shift
      next[i] = j >= 0 && j < n ? s.values[j] : Number.NaN
    }
    const changed = msg.series.find((c) => c.name === s.name)
    if (changed) changed.values.forEach((v, i) => (next[from + i] = v === null ? Number.NaN : v))
    return { ...s, values: next }
  })
  return { ...prev, startMs: msg.window_start_ms, series, lag: msg.lag ?? prev.lag }
}

type Subscription = { spec: LiveSpec; handlers: LiveHandlers; frame: LiveFrame | null }

// Frames for every live query are applied as they arrive but handed to React
// at most once per animation frame, all together, so a fast stream renders
// at the screen's rate and a hidden tab keeps only each query's latest frame.
const pending = new Set<Subscription>()
let flushFrame = 0

function deliver(sub: Subscription) {
  pending.add(sub)
  if (!flushFrame) flushFrame = requestAnimationFrame(flush)
}

function flush() {
  flushFrame = 0
  const subs = [...pending]
  pending.clear()
  for (const sub of subs) if (sub.frame) sub.handlers.onFrame(sub.frame)
}

// Connection carries up to eight live queries over one WebSocket, which is
// the server's limit per connection, and resubscribes them all on reconnect.
class Connection {
  private socket: WebSocket | null = null
  private ready = false
  private attempt = 0
  private retry: ReturnType<typeof setTimeout> | undefined
  private reauth: ReturnType<typeof setInterval> | undefined
  private idle: ReturnType<typeof setTimeout> | undefined
  private closed = false
  readonly subs = new Map<string, Subscription>()

  private readonly url: string
  private readonly onEmpty: () => void

  constructor(url: string, onEmpty: () => void) {
    this.url = url
    this.onEmpty = onEmpty
    void this.connect()
  }

  add(id: string, sub: Subscription) {
    clearTimeout(this.idle)
    this.subs.set(id, sub)
    sub.handlers.onStatus(this.ready ? 'live' : 'connecting')
    if (this.ready) this.send({ type: 'subscribe', id, ...sub.spec })
  }

  remove(id: string) {
    const sub = this.subs.get(id)
    if (!sub) return
    this.subs.delete(id)
    pending.delete(sub)
    if (this.ready) this.send({ type: 'unsubscribe', id })
    if (this.subs.size === 0) this.idle = setTimeout(() => this.close(), idleCloseMs)
  }

  close() {
    this.closed = true
    clearTimeout(this.retry)
    clearInterval(this.reauth)
    this.socket?.close(1000)
    this.onEmpty()
  }

  private send(msg: object) {
    if (this.socket?.readyState === WebSocket.OPEN) this.socket.send(JSON.stringify(msg))
  }

  private status(s: LiveStatus) {
    for (const sub of this.subs.values()) sub.handlers.onStatus(s)
  }

  private async connect() {
    let token: string
    try {
      token = await session.accessToken()
    } catch {
      this.status('failed')
      return
    }
    if (this.closed) return
    const ws = new WebSocket(this.url)
    this.socket = ws
    ws.onopen = () => ws.send(JSON.stringify({ type: 'auth', token }))
    ws.onmessage = (event) => this.receive(JSON.parse(event.data as string) as ServerMessage)
    ws.onclose = (event) => {
      this.ready = false
      clearInterval(this.reauth)
      if (this.closed) return
      if (event.code === 1008) {
        this.status('failed')
        for (const sub of this.subs.values()) {
          sub.handlers.onProblem({ message: event.reason || 'Live queries are not available for this vehicle' })
        }
        return
      }
      this.status('reconnecting')
      this.retry = setTimeout(() => void this.connect(), Math.min(10_000, 500 * 2 ** this.attempt++))
    }
  }

  private receive(msg: ServerMessage) {
    if (msg.type === 'ready') {
      this.ready = true
      this.attempt = 0
      for (const [id, sub] of this.subs) this.send({ type: 'subscribe', id, ...sub.spec })
      this.reauth = setInterval(() => {
        void session
          .accessToken()
          .then((t) => this.send({ type: 'auth', token: t }))
          .catch(() => this.socket?.close())
      }, reauthMs)
      return
    }
    const sub = msg.id ? this.subs.get(msg.id) : undefined
    if (!sub) return
    if (msg.type === 'error') {
      sub.handlers.onProblem({ message: msg.message, query: msg.query, pos: msg.pos })
    } else if (msg.type === 'snapshot') {
      sub.handlers.onStatus('live')
      sub.handlers.onProblem(null)
      sub.frame = snapshot(msg)
      deliver(sub)
    } else if (sub.frame) {
      sub.frame = applyUpdate(sub.frame, msg)
      deliver(sub)
    }
  }
}

const pools = new Map<string, Connection[]>()
let nextId = 0

// subscribeLive runs one live query on a shared connection for the vehicle
// and returns a function that stops it.
export function subscribeLive(orgId: string, vehicleId: string, spec: LiveSpec, handlers: LiveHandlers) {
  const scheme = location.protocol === 'https:' ? 'wss' : 'ws'
  const url = `${scheme}://${location.host}/api${vehicleQueryPath(orgId, vehicleId)}/live`
  const pool = pools.get(url) ?? []
  pools.set(url, pool)
  let conn = pool.find((c) => c.subs.size < maxPerConnection)
  if (!conn) {
    const created: Connection = new Connection(url, () => {
      const i = pool.indexOf(created)
      if (i >= 0) pool.splice(i, 1)
    })
    conn = created
    pool.push(conn)
  }
  const id = `q${nextId++}`
  conn.add(id, { spec, handlers, frame: null })
  const owner = conn
  return () => owner.remove(id)
}
