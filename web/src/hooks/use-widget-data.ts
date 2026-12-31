import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import { useContext, useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react'
import type { Plot } from '@/components/query/charts'
import { CursorContext, type CursorState } from '@/hooks/use-cursor'
import { useLiveQuery, type LiveStatus } from '@/hooks/use-live-query'
import { request } from '@/lib/api'
import {
  problemOf,
  toNumbers,
  vehicleQueryPath,
  type MetricQuery,
  type MetricsResult,
  type QueryProblem,
} from '@/lib/query'
import { durationToken, encode, isLive, resolve, type Timeframe } from '@/lib/timeframe'
import type { Widget } from '@/lib/widgets'

export type WidgetData = {
  plot: Plot | null
  problem: QueryProblem | null
  loading: boolean
  live: LiveStatus | null
}

const pointsFor = (w: Widget) => (w.kind === 'map' ? 600 : w.kind === 'timeseries' ? 400 : 300)

type Replay = { from: number; to: number; grain: number; after: number }

// replayKey snaps a following replay to a grain so widgets re-query a few
// times a second rather than every frame. The query runs up to the next grain
// boundary past the playhead and readings beyond the playhead are trimmed on
// the client, so the window's start is off by at most one grain.
function replayKey(s: CursorState | undefined) {
  if (!s || s.playhead === null || !s.follow) return ''
  const grain = Math.round(Math.max(s.follow.before / 40, s.playing ? s.speed * 250 : 0, 100))
  const to = Math.ceil(s.playhead / grain) * grain
  return `${to - s.follow.before}:${to}:${grain}:${s.follow.after}`
}

const noop = () => () => {}

function useThrottled<T>(value: T, ms: number) {
  const [shown, setShown] = useState(value)
  const last = useRef(0)
  useEffect(() => {
    const id = setTimeout(
      () => {
        last.current = performance.now()
        setShown(value)
      },
      Math.max(0, last.current + ms - performance.now()),
    )
    return () => clearTimeout(id)
  }, [value, ms])
  return shown
}

function useReplay(): Replay | null {
  const store = useContext(CursorContext)
  const key = useThrottled(
    useSyncExternalStore(store?.subscribe ?? noop, () => replayKey(store?.get())),
    150,
  )
  return useMemo(() => {
    if (!key) return null
    const [from, to, grain, after] = key.split(':').map(Number)
    return { from, to, grain, after }
  }, [key])
}

function metricsOptions(
  orgId: string,
  vehicleId: string,
  queries: MetricQuery[],
  interval: string | undefined,
  points: number,
  range: Timeframe,
  replay: boolean,
) {
  return {
    queryKey: ['query', orgId, vehicleId, 'widget', queries, interval, points, encode(range)] as const,
    queryFn: () => {
      const { from, to } = resolve(range)
      return request<MetricsResult>('POST', `${vehicleQueryPath(orgId, vehicleId)}/metrics`, {
        queries,
        from: new Date(from).toISOString(),
        to: new Date(to).toISOString(),
        interval,
        points,
      })
    },
    staleTime: replay ? Infinity : 30_000,
    retry: false,
  }
}

export function useWidgetData(orgId: string, vehicleId: string, widget: Widget, tf: Timeframe): WidgetData {
  const queries: MetricQuery[] = widget.kind === 'note' ? [] : widget.queries.filter((q) => q.expr.trim())
  const interval = widget.interval || undefined
  const following = useReplay()
  const replay = widget.kind === 'map' ? null : following
  const streaming = isLive(tf) && queries.length > 0 && !replay
  // Charts also draw the follow window's span after the playhead; nothing
  // else evaluates readings past it.
  const ahead = replay && widget.kind === 'timeseries' ? replay.after : 0
  const range: Timeframe = replay ? { kind: 'absolute', from: replay.from, to: replay.to + ahead } : tf
  const points = replay
    ? Math.min(pointsFor(widget), Math.max(2, Math.round((replay.to + ahead - replay.from) / 1000)))
    : pointsFor(widget)
  const client = useQueryClient()

  const history = useQuery({
    ...metricsOptions(orgId, vehicleId, queries, interval, points, range, replay !== null),
    enabled: !streaming && queries.length > 0,
    refetchInterval: !replay && tf.kind === 'relative' && tf.live ? 30_000 : false,
    placeholderData: keepPreviousData,
  })

  const signature = JSON.stringify(queries)
  useEffect(() => {
    const qs: MetricQuery[] = JSON.parse(signature)
    if (!replay || qs.length === 0) return
    const next: Timeframe = {
      kind: 'absolute',
      from: replay.from + replay.grain,
      to: replay.to + replay.grain + ahead,
    }
    void client.prefetchQuery(metricsOptions(orgId, vehicleId, qs, interval, points, next, true))
  }, [client, orgId, vehicleId, signature, interval, points, replay, ahead])

  const stream = useLiveQuery(
    orgId,
    vehicleId,
    streaming && tf.kind === 'relative' ? { queries, window: durationToken(tf.ms), interval, points } : null,
  )

  const plot = useMemo((): Plot | null => {
    const labels = widget.labels ?? {}
    if (streaming) {
      const f = stream.frame
      if (!f || f.series.length === 0) return null
      const n = f.series[0].values.length
      return {
        x: Array.from({ length: n }, (_, i) => f.startMs + i * f.stepMs),
        series: f.series.map((s) => ({ name: s.name, label: labels[s.name] ?? s.name, values: s.values })),
        stepMs: f.stepMs,
      }
    }
    const d = history.data
    if (!d || d.series.length === 0) return null
    const n = d.series[0].values.length
    return {
      x: Array.from({ length: n }, (_, i) => d.start_ms + i * d.step_ms),
      series: d.series.map((s) => ({ name: s.name, label: labels[s.name] ?? s.name, values: toNumbers(s.values) })),
      stepMs: d.step_ms,
    }
  }, [streaming, stream.frame, history.data, widget.labels])

  return {
    plot,
    problem: streaming ? stream.problem : problemOf(history.error),
    loading: streaming ? !stream.frame && !stream.problem : history.isPending && queries.length > 0,
    live: streaming ? stream.status : null,
  }
}
