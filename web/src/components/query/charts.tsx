import { useCallback, useMemo, useState } from 'react'
import { LineChart, type LineSeries } from '@/components/charts/line-chart'
import { tickFormat, timeTicks } from '@/components/charts/scale'
import { domainOf, formatAxis, formatNumber, seriesColors } from '@/lib/chart-format'
import { nearestIndex } from '@/hooks/use-cursor'
import { Empty } from './empty'

export type Plot = { x: number[]; series: { name: string; label: string; values: number[] }[]; stepMs: number }

export function Charts({
  plot,
  timeZone,
  height = 280,
  formatValue = formatNumber,
  fit = false,
  cursor,
  onCursor,
  window,
  now,
}: {
  plot: Plot
  timeZone?: string
  height?: number
  formatValue?: (v: number) => string
  fit?: boolean
  cursor?: number | null
  onCursor?: (ms: number | null) => void
  window?: [number, number] | null
  now?: number | null
}) {
  const [localHover, setLocalHover] = useState<number | null>(null)
  const x = plot.x
  const synced = cursor !== undefined && onCursor !== undefined
  const hover = synced ? (cursor === null ? null : nearestIndex(x, cursor, plot.stepMs)) : localHover
  const setHover = useCallback(
    (i: number | null) => (synced ? onCursor(i === null ? null : x[i]) : setLocalHover(i)),
    [synced, onCursor, x],
  )
  const groups = useMemo(() => {
    const out: { lines: LineSeries[]; domain: [number, number] | null; names: string[] }[] = []
    for (let i = 0; i < plot.series.length; i += 4) {
      const group = plot.series.slice(i, i + 4)
      out.push({
        lines: group.map((s, j) => ({ key: s.name, label: s.label, color: seriesColors[j], values: s.values })),
        domain: domainOf(group.flatMap((s) => s.values)),
        names: group.map((s) => s.name),
      })
    }
    return out
  }, [plot.series])
  const [from, to] = window ?? [x[0], x[x.length - 1]]
  const formatX = useMemo(() => tickFormat(from, to, timeZone), [from, to, timeZone])
  return (
    <div className="space-y-4">
      {groups.map(({ lines, domain, names }, gi) => {
        if (!domain || x.length < 2) {
          return <Empty key={gi}>No readings in this range for {names.join(', ')}.</Empty>
        }
        return (
          <LineChart
            key={gi}
            x={x}
            series={lines}
            domain={domain}
            unit=""
            height={
              fit
                ? Math.max(
                    60,
                    Math.floor((height - 16 * (groups.length - 1)) / groups.length) - (lines.length > 1 ? 24 : 0),
                  )
                : groups.length > 1
                  ? Math.round(height * 0.72)
                  : height
            }
            formatX={formatX}
            formatY={formatAxis}
            formatValue={formatValue}
            ticks={timeTicks}
            hover={hover}
            onHover={setHover}
            xDomain={window ?? undefined}
            cursorX={synced ? cursor : undefined}
            future={window && now != null ? now : undefined}
            playhead={now}
          />
        )
      })}
    </div>
  )
}
