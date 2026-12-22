import { useId, useState } from 'react'
import { formatClock, linear, niceTicks, useWidth } from './scale'

export type LineSeries = { key: string; label: string; color: string; values: number[] }

type LineChartProps = {
  x: number[]
  series: LineSeries[]
  domain: [number, number]
  unit: string
  height?: number
  decimals?: number
  showXAxis?: boolean
  formatX?: (v: number) => string
  formatY?: (v: number) => string
  formatValue?: (v: number) => string
  // Pass both to sync the crosshair across stacked charts that share an x axis.
  hover?: number | null
  onHover?: (index: number | null) => void
}

const PAD = { top: 10, right: 12, left: 40 }

export function LineChart({
  x,
  series,
  domain,
  unit,
  height = 220,
  decimals = 0,
  showXAxis = true,
  formatX = formatClock,
  formatY = String,
  formatValue,
  hover: controlledHover,
  onHover,
}: LineChartProps) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [localHover, setLocalHover] = useState<number | null>(null)
  const gradientId = useId()
  const hover = controlledHover !== undefined ? controlledHover : localHover
  const setHover = onHover ?? setLocalHover

  const bottom = showXAxis ? 22 : 6
  const innerWidth = Math.max(0, width - PAD.left - PAD.right)
  const innerHeight = height - PAD.top - bottom
  const baseline = PAD.top + innerHeight
  const last = x.length - 1
  const sx = linear([x[0], x[last]], [PAD.left, PAD.left + innerWidth])
  const sy = linear(domain, [baseline, PAD.top])
  const yTicks = niceTicks(domain[0], domain[1], 4).filter((t) => t >= domain[0] && t <= domain[1])
  const xTicks = niceTicks(x[0], x[last], Math.max(2, Math.floor(innerWidth / 110))).filter(
    (t) => t >= x[0] && t <= x[last],
  )
  const single = series.length === 1

  const onMove = (e: React.PointerEvent<SVGRectElement>) => {
    const box = e.currentTarget.getBoundingClientRect()
    const ratio = (e.clientX - box.left) / box.width
    setHover(Math.min(last, Math.max(0, Math.round(ratio * last))))
  }

  const points = (values: number[]) => values.map((v, i) => `${sx(x[i]).toFixed(1)},${sy(v).toFixed(1)}`).join(' ')
  const marker = hover ?? last

  return (
    <div className="space-y-2">
      {!single && (
        <ul className="flex flex-wrap gap-x-4 gap-y-1">
          {series.map((s) => (
            <li key={s.key} className="flex items-center gap-1.5 text-xs text-muted-foreground">
              <span className="h-0.5 w-3 rounded-full" style={{ background: s.color }} />
              {s.label}
            </li>
          ))}
        </ul>
      )}
      <div ref={ref} className="relative" style={{ height }}>
        {width > 0 && (
          <svg
            width={width}
            height={height}
            className="overflow-visible"
            role="img"
            aria-label={series.map((s) => s.label).join(', ')}
          >
            <defs>
              {single && (
                <linearGradient id={gradientId} x1="0" x2="0" y1="0" y2="1">
                  <stop offset="0%" stopColor={series[0].color} stopOpacity={0.28} />
                  <stop offset="100%" stopColor={series[0].color} stopOpacity={0} />
                </linearGradient>
              )}
            </defs>
            {yTicks.map((t) => (
              <g key={t}>
                <line x1={PAD.left} x2={PAD.left + innerWidth} y1={sy(t)} y2={sy(t)} className="stroke-chart-grid" />
                <text
                  x={PAD.left - 8}
                  y={sy(t)}
                  dy="0.32em"
                  textAnchor="end"
                  className="fill-subtle-foreground font-mono text-[10px] tabular-nums"
                >
                  {formatY(t)}
                </text>
              </g>
            ))}
            <line x1={PAD.left} x2={PAD.left + innerWidth} y1={baseline} y2={baseline} className="stroke-chart-axis" />
            {showXAxis &&
              xTicks.map((t) => (
                <text
                  key={t}
                  x={sx(t)}
                  y={height - 5}
                  textAnchor="middle"
                  className="fill-subtle-foreground font-mono text-[10px] tabular-nums"
                >
                  {formatX(t)}
                </text>
              ))}
            {single && (
              <polygon
                points={`${PAD.left},${baseline} ${points(series[0].values)} ${PAD.left + innerWidth},${baseline}`}
                fill={`url(#${CSS.escape(gradientId)})`}
              />
            )}
            {series.map((s) => (
              <polyline
                key={s.key}
                points={points(s.values)}
                fill="none"
                stroke={s.color}
                strokeWidth={2}
                strokeLinejoin="round"
                strokeLinecap="round"
              />
            ))}
            {hover !== null && (
              <line
                x1={sx(x[hover])}
                x2={sx(x[hover])}
                y1={PAD.top}
                y2={baseline}
                className="stroke-hud"
                strokeWidth={1}
              />
            )}
            {series.map((s) => (
              <circle
                key={s.key}
                cx={sx(x[marker])}
                cy={sy(s.values[marker])}
                r={4}
                fill={s.color}
                className="stroke-panel"
                strokeWidth={2}
              />
            ))}
            <rect
              x={PAD.left}
              y={PAD.top}
              width={innerWidth}
              height={innerHeight}
              fill="transparent"
              onPointerMove={onMove}
              onPointerLeave={() => setHover(null)}
            />
          </svg>
        )}
        {hover !== null && (
          <div
            className="pointer-events-none absolute top-0 z-10 min-w-28 rounded-md border bg-popover px-2.5 py-1.5 shadow-lg"
            style={sx(x[hover]) > width / 2 ? { right: width - sx(x[hover]) + 10 } : { left: sx(x[hover]) + 10 }}
          >
            <div className="mb-0.5 font-mono text-[11px] text-muted-foreground">{formatX(x[hover])}</div>
            {series.map((s) => (
              <div key={s.key} className="flex items-center gap-2 text-xs">
                <span className="h-0.5 w-3 rounded-full" style={{ background: s.color }} />
                <span className="font-mono font-semibold tabular-nums">
                  {formatValue ? formatValue(s.values[hover]) : s.values[hover].toFixed(decimals)} {unit}
                </span>
                {!single && <span className="text-muted-foreground">{s.label}</span>}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
