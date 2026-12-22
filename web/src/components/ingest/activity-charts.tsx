import { useState } from 'react'
import { LineChart, type LineSeries } from '@/components/charts/line-chart'
import { niceTicks } from '@/components/charts/scale'
import { formatCompact, formatCount } from '@/lib/format'
import { transportOrder, transports, type Activity, type StreamActivity } from '@/lib/ingest'

const timeFormat = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' })
const dayTimeFormat = new Intl.DateTimeFormat(undefined, { weekday: 'short', hour: '2-digit', minute: '2-digit' })

function bucketLabel(seconds: number) {
  if (seconds < 3600) return `${seconds / 60} min`
  return `${seconds / 3600} h`
}

function seriesBy(streams: StreamActivity[], pick: (s: StreamActivity) => number[], buckets: number): LineSeries[] {
  return transportOrder
    .filter((t) => streams.some((s) => s.transport === t))
    .map((t) => {
      const values = new Array<number>(buckets).fill(0)
      for (const s of streams) {
        if (s.transport !== t) continue
        pick(s).forEach((v, i) => (values[i] += v))
      }
      return { key: t, label: transports[t].label, color: transports[t].color, values }
    })
}

function domainOf(series: LineSeries[]): [number, number] {
  const max = Math.max(0, ...series.flatMap((s) => s.values))
  if (max === 0) return [0, 4]
  const ticks = niceTicks(0, max, 4)
  return [0, ticks[ticks.length - 1]]
}

export function ActivityCharts({ activity, streams }: { activity: Activity; streams: StreamActivity[] }) {
  const [hover, setHover] = useState<number | null>(null)
  const from = Date.parse(activity.from)
  const bucketMs = activity.bucket_seconds * 1000
  const buckets = Math.round((Date.parse(activity.to) - from) / bucketMs)
  const x = Array.from({ length: buckets }, (_, i) => i)
  const longRange = buckets * bucketMs > 86_400_000
  const formatX = (i: number) => (longRange ? dayTimeFormat : timeFormat).format(new Date(from + i * bucketMs))
  const per = bucketLabel(activity.bucket_seconds)

  const accepted = seriesBy(streams, (s) => s.accepted_series, buckets)
  const flagged = seriesBy(streams, (s) => s.flagged_series, buckets)

  if (accepted.length === 0) {
    return <p className="py-16 text-center text-sm text-muted-foreground">Nothing uploaded in this range.</p>
  }
  return (
    <div className="space-y-4">
      <div>
        <div className="mb-1 text-xs text-muted-foreground">Signals stored · per {per}</div>
        <LineChart
          x={x}
          series={accepted}
          domain={domainOf(accepted)}
          unit="signals"
          height={180}
          showXAxis={false}
          formatX={formatX}
          formatY={formatCompact}
          formatValue={formatCount}
          hover={hover}
          onHover={setHover}
        />
      </div>
      <div>
        <div className="mb-1 text-xs text-muted-foreground">Messages with problems · per {per}</div>
        <LineChart
          x={x}
          series={flagged}
          domain={domainOf(flagged)}
          unit="messages"
          height={120}
          formatX={formatX}
          formatY={formatCompact}
          formatValue={formatCount}
          hover={hover}
          onHover={setHover}
        />
      </div>
    </div>
  )
}
