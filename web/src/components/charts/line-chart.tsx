import { useState } from 'react'
import { formatClock, linear, niceTicks, useWidth } from './scale'

export type LineSeries = { key: string; label: string; color: string; values: number[] }

type LineChartProps = {
  x: number[]
  series: LineSeries[]
  domain: [number, number]
  unit: string
  height?: number
  decimals?: number
}

const PAD = { top: 12, right: 12, bottom: 24, left: 36 }

export function LineChart({ x, series, domain, unit, height = 220, decimals = 0 }: LineChartProps) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [hover, setHover] = useState<number | null>(null)

  const innerWidth = Math.max(0, width - PAD.left - PAD.right)
  const innerHeight = height - PAD.top - PAD.bottom
  const sx = linear([x[0], x[x.length - 1]], [PAD.left, PAD.left + innerWidth])
  const sy = linear(domain, [PAD.top + innerHeight, PAD.top])
  const yTicks = niceTicks(domain[0], domain[1], 4)
  const xTicks = niceTicks(x[0], x[x.length - 1], Math.max(2, Math.floor(innerWidth / 110))).filter(
    (t) => t >= x[0] && t <= x[x.length - 1],
  )
  const single = series.length === 1

  const onMove = (e: React.PointerEvent<SVGRectElement>) => {
    const box = e.currentTarget.getBoundingClientRect()
    const ratio = (e.clientX - box.left) / box.width
    setHover(Math.min(x.length - 1, Math.max(0, Math.round(ratio * (x.length - 1)))))
  }

  const points = (values: number[]) => values.map((v, i) => `${sx(x[i]).toFixed(1)},${sy(v).toFixed(1)}`).join(' ')
  const last = x.length - 1

  return (
    <div className="space-y-3">
      {!single && (
        <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
          {series.map((s) => (
            <li key={s.key} className="flex items-center gap-1.5">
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
            {yTicks.map((t) => (
              <g key={t}>
                <line x1={PAD.left} x2={PAD.left + innerWidth} y1={sy(t)} y2={sy(t)} className="stroke-chart-grid" />
                <text
                  x={PAD.left - 8}
                  y={sy(t)}
                  dy="0.32em"
                  textAnchor="end"
                  className="fill-muted-foreground text-[11px] tabular-nums"
                >
                  {t}
                </text>
              </g>
            ))}
            <line
              x1={PAD.left}
              x2={PAD.left + innerWidth}
              y1={PAD.top + innerHeight}
              y2={PAD.top + innerHeight}
              className="stroke-chart-axis"
            />
            {xTicks.map((t) => (
              <text
                key={t}
                x={sx(t)}
                y={height - 6}
                textAnchor="middle"
                className="fill-muted-foreground text-[11px] tabular-nums"
              >
                {formatClock(t)}
              </text>
            ))}
            {single && (
              <polygon
                points={`${PAD.left},${PAD.top + innerHeight} ${points(series[0].values)} ${PAD.left + innerWidth},${PAD.top + innerHeight}`}
                fill={series[0].color}
                opacity={0.1}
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
            {hover === null &&
              series.map((s) => (
                <circle
                  key={s.key}
                  cx={sx(x[last])}
                  cy={sy(s.values[last])}
                  r={4}
                  fill={s.color}
                  className="stroke-card"
                  strokeWidth={2}
                />
              ))}
            {hover !== null && (
              <g>
                <line
                  x1={sx(x[hover])}
                  x2={sx(x[hover])}
                  y1={PAD.top}
                  y2={PAD.top + innerHeight}
                  className="stroke-muted-foreground"
                  strokeWidth={1}
                />
                {series.map((s) => (
                  <circle
                    key={s.key}
                    cx={sx(x[hover])}
                    cy={sy(s.values[hover])}
                    r={4}
                    fill={s.color}
                    className="stroke-card"
                    strokeWidth={2}
                  />
                ))}
              </g>
            )}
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
            className="pointer-events-none absolute top-1 z-10 min-w-32 rounded-md border bg-popover px-3 py-2 text-xs shadow-md"
            style={sx(x[hover]) > width / 2 ? { right: width - sx(x[hover]) + 12 } : { left: sx(x[hover]) + 12 }}
          >
            <div className="mb-1 text-muted-foreground tabular-nums">{formatClock(x[hover])}</div>
            {series.map((s) => (
              <div key={s.key} className="flex items-center gap-2">
                <span className="h-0.5 w-3 rounded-full" style={{ background: s.color }} />
                <span className="font-semibold tabular-nums">
                  {s.values[hover].toFixed(decimals)} {unit}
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
