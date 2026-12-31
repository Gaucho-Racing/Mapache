import { useState } from 'react'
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
  const [lo, hi] = window ? sliceOf(plot.x, window) : [0, plot.x.length]
  const x = window ? plot.x.slice(lo, hi) : plot.x
  const synced = cursor !== undefined && onCursor !== undefined
  const hover = synced ? (cursor === null ? null : nearestIndex(x, cursor, plot.stepMs)) : localHover
  const setHover = synced ? (i: number | null) => onCursor(i === null ? null : x[i]) : setLocalHover
  const groups: Plot['series'][] = []
  for (let i = 0; i < plot.series.length; i += 4) groups.push(plot.series.slice(i, i + 4))
  const [from, to] = window ?? [plot.x[0], plot.x[plot.x.length - 1]]
  return (
    <div className="space-y-4">
      {groups.map((group, gi) => {
        const lines: LineSeries[] = group.map((s, i) => ({
          key: s.name,
          label: s.label,
          color: seriesColors[i],
          values: window ? s.values.slice(lo, hi) : s.values,
        }))
        const domain = domainOf(group.flatMap((s) => s.values))
        if (!domain || x.length < 2) {
          return <Empty key={gi}>No readings in this range for {group.map((s) => s.name).join(', ')}.</Empty>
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
                    Math.floor((height - 16 * (groups.length - 1)) / groups.length) - (group.length > 1 ? 24 : 0),
                  )
                : groups.length > 1
                  ? Math.round(height * 0.72)
                  : height
            }
            formatX={tickFormat(from, to, timeZone)}
            formatY={formatAxis}
            formatValue={formatValue}
            ticks={timeTicks}
            hover={hover}
            onHover={setHover}
            xDomain={window ?? undefined}
            cursorX={synced ? cursor : undefined}
            future={window && now != null ? now : undefined}
          />
        )
      })}
    </div>
  )
}

// sliceOf is the index range covering a window, with one sample either side
// so lines run to the window's edges.
function sliceOf(xs: number[], [from, to]: [number, number]): [number, number] {
  let lo = 0
  while (lo < xs.length && xs[lo] < from) lo++
  let hi = lo
  while (hi < xs.length && xs[hi] <= to) hi++
  return [Math.max(0, lo - 1), Math.min(xs.length, hi + 1)]
}
