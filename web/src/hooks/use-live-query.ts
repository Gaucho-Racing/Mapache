import { useEffect, useState } from 'react'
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

export type LiveSpec = {
  queries: MetricQuery[]
  window: string
  interval?: string
  points?: number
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
const subscriptionId = 'q'

function socketUrl(orgId: string, vehicleId: string) {
  const scheme = location.protocol === 'https:' ? 'wss' : 'ws'
  return `${scheme}://${location.host}/api${vehicleQueryPath(orgId, vehicleId)}/live`
}

const numbers = (values: (number | null)[]) => values.map((v) => (v === null ? Number.NaN : v))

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

export function useLiveQuery(orgId: string, vehicleId: string, spec: LiveSpec | null) {
  const [frame, setFrame] = useState<LiveFrame | null>(null)
  const [status, setStatus] = useState<LiveStatus>('connecting')
  const [problem, setProblem] = useState<QueryProblem | null>(null)
  const key = spec ? JSON.stringify(spec) : null

  useEffect(() => {
    if (!key) return
    const current = JSON.parse(key) as LiveSpec
    let socket: WebSocket | null = null
    let closed = false
    let attempt = 0
    let retry: ReturnType<typeof setTimeout> | undefined
    let reauth: ReturnType<typeof setInterval> | undefined

    setFrame(null)
    setProblem(null)
    setStatus('connecting')

    const connect = async () => {
      let token: string
      try {
        token = await session.accessToken()
      } catch {
        setStatus('failed')
        return
      }
      if (closed) return
      const ws = new WebSocket(socketUrl(orgId, vehicleId))
      socket = ws
      ws.onopen = () => ws.send(JSON.stringify({ type: 'auth', token }))
      ws.onmessage = (event) => {
        const msg = JSON.parse(event.data as string) as ServerMessage
        switch (msg.type) {
          case 'ready':
            attempt = 0
            ws.send(JSON.stringify({ type: 'subscribe', id: subscriptionId, ...current }))
            reauth = setInterval(() => {
              void session
                .accessToken()
                .then((t) => ws.readyState === WebSocket.OPEN && ws.send(JSON.stringify({ type: 'auth', token: t })))
                .catch(() => ws.close())
            }, reauthMs)
            return
          case 'error':
            setProblem({ message: msg.message, query: msg.query, pos: msg.pos })
            return
          case 'snapshot':
            setStatus('live')
            setProblem(null)
            setFrame({
              startMs: msg.window_start_ms,
              stepMs: msg.step_ms,
              series: msg.series.map((s) => ({ name: s.name, expr: s.expr, values: numbers(s.values) })),
              lag: msg.lag ?? null,
              stats: msg.stats ?? null,
              warnings: msg.warnings ?? [],
            })
            return
          case 'update':
            setFrame((prev) => (prev ? applyUpdate(prev, msg) : prev))
            return
        }
      }
      ws.onclose = (event) => {
        clearInterval(reauth)
        if (closed) return
        if (event.code === 1008) {
          setStatus('failed')
          setProblem({ message: event.reason || 'Live queries are not available for this vehicle' })
          return
        }
        setStatus('reconnecting')
        const delay = Math.min(10_000, 500 * 2 ** attempt++)
        retry = setTimeout(() => void connect(), delay)
      }
    }
    void connect()

    return () => {
      closed = true
      clearTimeout(retry)
      clearInterval(reauth)
      socket?.close(1000)
    }
  }, [orgId, vehicleId, key])

  return { frame, status, problem }
}
