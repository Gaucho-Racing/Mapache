import { useRef } from 'react'
import { LineChart } from '@/components/charts/line-chart'
import { CHART_PAD, formatClock } from '@/components/charts/scale'
import { Panel } from '@/components/hud/panel'
import type { Series } from '../query'
import { useFrame } from '../store'
import { fromTime, type ViewState } from '../view'
import type { WidgetProps } from '../widget'

export type TelemetryChart = {
  label: string
  unit: string
  min: number
  max: number
  decimals?: number
  height?: number
  signals: { name: string; label: string }[]
}

export type TelemetryParams = { title?: string; charts: TelemetryChart[] }

const COLORS = ['var(--series-1)', 'var(--series-2)', 'var(--series-3)', 'var(--series-4)']

// x is in the view's domain; labels count from the session start.
function clockFormatter(view: ViewState) {
  const origin = view.domain === 'time' ? view.spans[0].t0 : 0
  return (x: number) => formatClock((x - origin) / 1_000_000)
}

export function Telemetry({ view, params, data, emit }: WidgetProps<TelemetryParams>) {
  const series = (data.data[0] as Series[] | undefined) ?? []
  const byName = new Map(series.map((s) => [s.name, s]))
  const formatX = clockFormatter(view)
  const seconds = Math.round((view.view[1] - view.view[0]) / 1_000_000)

  return (
    <Panel
      title={params.title ?? 'Telemetry'}
      channel={params.charts.map((c) => c.label).join(' · ')}
      meta={data.error ? 'Data unavailable' : `${formatClock(seconds)} window`}
      className="h-full"
    >
      <div className="space-y-4" onPointerLeave={() => emit({ type: 'hover', x: null })}>
        {params.charts.map((chart, i) => (
          <ChartRow
            key={chart.label}
            chart={chart}
            series={chart.signals.map((s) => byName.get(s.name))}
            view={view}
            formatX={formatX}
            showXAxis={i === params.charts.length - 1}
            onHover={(x) => emit({ type: 'hover', x })}
          />
        ))}
      </div>
    </Panel>
  )
}

function ChartRow({
  chart,
  series,
  view,
  formatX,
  showXAxis,
  onHover,
}: {
  chart: TelemetryChart
  series: (Series | undefined)[]
  view: ViewState
  formatX: (x: number) => string
  showXAxis: boolean
  onHover: (x: number | null) => void
}) {
  const height = chart.height ?? 150
  const span = view.spans[0]
  const loaded = series.every((s) => s && s.ts.length > 1)
  // Gaps are dropped rather than drawn as zero; LineChart has no gap support yet.
  const length = loaded ? Math.min(...series.map((s) => s!.ts.length)) : 0
  const keep = loaded
    ? Array.from({ length }, (_, i) => i).filter((i) => series.every((s) => s!.value[i] !== null))
    : []
  const x = keep.map((i) => fromTime(view, span, series[0]!.ts[i]))
  const lines = chart.signals.map((signal, n) => ({
    key: signal.name,
    label: signal.label,
    color: COLORS[n],
    values: keep.map((i) => series[n]!.value[i] as number),
  }))

  const overlay = useRef<HTMLDivElement>(null)
  const line = useRef<HTMLDivElement>(null)
  const readout = useRef<HTMLDivElement>(null)

  useFrame((frame) => {
    const box = overlay.current
    if (!box || !line.current || !readout.current) return
    const width = box.clientWidth - CHART_PAD.left - CHART_PAD.right
    const at = frame.cursor
    if (at === null || x.length < 2 || at < x[0] || at > x[x.length - 1]) {
      box.style.visibility = 'hidden'
      return
    }
    const ratio = (at - x[0]) / (x[x.length - 1] - x[0])
    const i = Math.round(ratio * (x.length - 1))
    const left = CHART_PAD.left + ratio * width
    line.current.style.transform = `translateX(${left}px)`
    readout.current.textContent = `${formatX(at)}  ${lines
      .map((l) => `${l.values[i].toFixed(chart.decimals ?? 0)} ${chart.unit}${lines.length > 1 ? ` ${l.label}` : ''}`)
      .join('  ')}`
    box.style.visibility = 'visible'
  })

  return (
    <div>
      <div className="mb-1 text-xs text-muted-foreground">
        {chart.label} · {chart.unit}
      </div>
      <div className="relative">
        {x.length > 1 ? (
          <LineChart
            x={x}
            series={lines}
            domain={[chart.min, chart.max]}
            unit={chart.unit}
            decimals={chart.decimals}
            height={height}
            showXAxis={showXAxis}
            formatX={formatX}
            hover={null}
            onHover={(index) => onHover(index === null ? null : x[index])}
          />
        ) : (
          <div style={{ height }} className="rounded-lg bg-panel-raised" />
        )}
        <div
          ref={overlay}
          className="pointer-events-none invisible absolute inset-x-0 bottom-0"
          style={{ height }}
          aria-hidden
        >
          <div
            ref={line}
            className="absolute left-0 w-px bg-hud"
            style={{ top: CHART_PAD.top, bottom: showXAxis ? 22 : 6 }}
          />
          <div
            ref={readout}
            className="absolute top-0 right-3 rounded-md border bg-popover px-2 py-1 font-mono text-[11px] whitespace-pre tabular-nums shadow-lg"
          />
        </div>
      </div>
    </div>
  )
}
