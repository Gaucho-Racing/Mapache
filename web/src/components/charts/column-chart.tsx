import { useState } from 'react'
import { useDesign } from '@/lib/design'
import { linear, niceTicks, useWidth } from './scale'

export type Column = { key: string; label: string; value: number; tooltip: string; note?: string }

type ColumnChartProps = {
  columns: Column[]
  color: string
  unit: string
  height?: number
}

const PAD = { top: 20, right: 8, bottom: 24, left: 36 }
const MAX_BAR = 24

function roundedTop(x: number, y: number, w: number, h: number, radius: number) {
  const r = Math.min(radius, h, w / 2)
  return `M${x},${y + h}V${y + r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + r}V${y + h}Z`
}

export function ColumnChart({ columns, color, unit, height = 200 }: ColumnChartProps) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [hover, setHover] = useState<number | null>(null)
  const radius = useDesign().corners === 'square' ? 0 : 4

  const innerWidth = Math.max(0, width - PAD.left - PAD.right)
  const innerHeight = height - PAD.top - PAD.bottom
  const max = Math.max(...columns.map((c) => c.value))
  const yTicks = niceTicks(0, max, 3)
  const top = yTicks[yTicks.length - 1]
  const sy = linear([0, top], [PAD.top + innerHeight, PAD.top])
  const band = innerWidth / columns.length
  const barWidth = Math.min(MAX_BAR, band * 0.6)
  const baseline = PAD.top + innerHeight

  return (
    <div ref={ref} className="relative" style={{ height }}>
      {width > 0 && (
        <svg width={width} height={height} role="img" aria-label="Gap to best lap per lap">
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
                {t === 0 ? '0' : `+${t}`}
              </text>
            </g>
          ))}
          {columns.map((c, i) => {
            const cx = PAD.left + band * i + band / 2
            const h = baseline - sy(c.value)
            return (
              <g key={c.key} onPointerEnter={() => setHover(i)} onPointerLeave={() => setHover(null)}>
                <rect
                  x={PAD.left + band * i}
                  y={PAD.top}
                  width={band}
                  height={innerHeight + PAD.bottom}
                  fill="transparent"
                />
                {h > 0 && (
                  <path
                    d={roundedTop(cx - barWidth / 2, baseline - h, barWidth, h, radius)}
                    fill={color}
                    opacity={hover === null || hover === i ? 1 : 0.45}
                  />
                )}
                {c.note && (
                  <text
                    x={cx}
                    y={baseline - h - 6}
                    textAnchor="middle"
                    className="fill-foreground text-[11px] font-medium"
                  >
                    {c.note}
                  </text>
                )}
                <text
                  x={cx}
                  y={height - 6}
                  textAnchor="middle"
                  className="fill-muted-foreground text-[11px] tabular-nums"
                >
                  {c.label}
                </text>
              </g>
            )
          })}
          <line x1={PAD.left} x2={PAD.left + innerWidth} y1={baseline} y2={baseline} className="stroke-chart-axis" />
        </svg>
      )}
      {hover !== null && (
        <div
          className="pointer-events-none absolute top-0 z-10 rounded-md border bg-popover px-3 py-2 text-xs shadow-md"
          style={{ left: Math.min(PAD.left + band * hover + band / 2 + 8, width - 140) }}
        >
          <div className="font-semibold tabular-nums">
            {columns[hover].value === 0 ? 'Best lap' : `+${columns[hover].value.toFixed(1)} ${unit}`}
          </div>
          <div className="text-muted-foreground">{columns[hover].tooltip}</div>
        </div>
      )}
    </div>
  )
}
