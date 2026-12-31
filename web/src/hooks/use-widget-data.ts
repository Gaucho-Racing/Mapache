import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'
import type { Plot } from '@/components/query/charts'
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

const pointsFor = (w: Widget) => (w.kind === 'route' ? 600 : w.kind === 'timeseries' ? 400 : 300)

export function useWidgetData(orgId: string, vehicleId: string, widget: Widget, tf: Timeframe): WidgetData {
  const queries: MetricQuery[] = widget.kind === 'note' ? [] : widget.queries.filter((q) => q.expr.trim())
  const interval = widget.interval || undefined
  const points = pointsFor(widget)
  const streaming = isLive(tf) && queries.length > 0
  const encoded = encode(tf)

  const history = useQuery({
    queryKey: ['query', orgId, vehicleId, 'widget', queries, interval, points, encoded] as const,
    queryFn: () => {
      const { from, to } = resolve(tf)
      return request<MetricsResult>('POST', `${vehicleQueryPath(orgId, vehicleId)}/metrics`, {
        queries,
        from: new Date(from).toISOString(),
        to: new Date(to).toISOString(),
        interval,
        points,
      })
    },
    enabled: !streaming && queries.length > 0,
    refetchInterval: tf.kind === 'relative' && tf.live ? 30_000 : false,
    placeholderData: keepPreviousData,
    staleTime: 30_000,
    retry: false,
  })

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
