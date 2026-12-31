import { useId, useMemo, useState } from 'react'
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
  // Called on click and drag, for charts that seek a shared playhead.
  onSelect?: (index: number) => void
  // x ranges to dim, such as data outside the span being inspected.
  dim?: [number, number][]
  ticks?: (min: number, max: number, count: number) => number[]
  // The x span to draw, when it differs from the data's own span; lines are
  // clipped to it.
  xDomain?: [number, number]
  // A time between samples to draw the crosshair at, so a moving cursor
  // glides rather than stepping from point to point.
  cursorX?: number | null
  // Dims everything drawn after this time, such as the stretch ahead of a
  // replay's playhead.
  future?: number
  // A replay's playhead, drawn as the cursor until the pointer hovers.
  playhead?: number | null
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
  onSelect,
  dim = [],
  ticks = niceTicks,
  xDomain,
  cursorX,
  future,
  playhead,
}: LineChartProps) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [localHover, setLocalHover] = useState<number | null>(null)
  const gradientId = useId()
  const clipId = useId()
  const hover = controlledHover !== undefined ? controlledHover : localHover
  const setHover = onHover ?? setLocalHover

  const bottom = showXAxis ? 22 : 6
  const innerWidth = Math.max(0, width - PAD.left - PAD.right)
  const innerHeight = height - PAD.top - bottom
  const baseline = PAD.top + innerHeight
  const last = x.length - 1
  const [x0, x1] = xDomain ?? [x[0], x[last]]
  const sx = linear([x0, x1], [PAD.left, PAD.left + innerWidth])
  const sy = linear(domain, [baseline, PAD.top])
  const yTicks = niceTicks(domain[0], domain[1], 4).filter((t) => t >= domain[0] && t <= domain[1])
  const xTicks = ticks(x0, x1, Math.max(2, Math.floor(innerWidth / 110))).filter((t) => t >= x0 && t <= x1)
  const single = series.length === 1

  // Lines are laid out once per dataset in milliseconds from the first sample
  // and placed with a transform, so a sliding window, a resize or a moving
  // cursor never rebuilds them.
  const origin = x[0]
  const lines = useMemo(() => {
    const y = linear(domain, [baseline, PAD.top])
    const points = (values: number[], run: number[]) =>
      run.map((i) => `${x[i] - origin},${y(values[i]).toFixed(1)}`).join(' ')
    return (
      <>
        {single &&
          runsOf(series[0].values).map((run) => (
            <polygon
              key={run[0]}
              points={`${x[run[0]] - origin},${baseline} ${points(series[0].values, run)} ${x[run[run.length - 1]] - origin},${baseline}`}
              fill={`url(#${CSS.escape(gradientId)})`}
            />
          ))}
        {series.flatMap((s) =>
          runsOf(s.values).map((run) => (
            <polyline
              key={`${s.key}-${run[0]}`}
              points={points(s.values, run)}
              fill="none"
              stroke={s.color}
              strokeWidth={2}
              strokeLinejoin="round"
              strokeLinecap="round"
              vectorEffect="non-scaling-stroke"
            />
          )),
        )}
      </>
    )
  }, [x, origin, series, domain, baseline, single, gradientId])
  const kx = innerWidth / (x1 - x0 || 1)

  const indexAt = (e: React.PointerEvent<SVGRectElement>) => {
    const box = e.currentTarget.getBoundingClientRect()
    const ratio = (e.clientX - box.left) / box.width
    if (!xDomain) return Math.min(last, Math.max(0, Math.round(ratio * last)))
    return nearest(x, x0 + ratio * (x1 - x0))
  }
  const onMove = (e: React.PointerEvent<SVGRectElement>) => {
    const i = indexAt(e)
    setHover(i)
    if (onSelect && e.buttons & 1) onSelect(i)
  }
  const onDown = (e: React.PointerEvent<SVGRectElement>) => {
    if (!onSelect) return
    e.currentTarget.setPointerCapture(e.pointerId)
    onSelect(indexAt(e))
  }

  const replaying = playhead != null && playhead >= x0 && playhead <= x1
  const pinned = replaying && hover === null
  const marker = hover ?? (pinned ? indexBefore(x, playhead) : last)
  const crossAt = cursorX != null && hover !== null ? cursorX : hover !== null ? x[hover] : null
  const dotAt = crossAt ?? (pinned ? playhead : x[marker])
  const glide = hover !== null ? cursorX : pinned ? playhead : null
  const valueAt = (values: number[], i: number) => {
    if (glide == null) return values[i]
    const j = x[i] <= glide ? i : i - 1
    if (j < 0 || j >= last) return values[i]
    const a = values[j]
    const b = values[j + 1]
    if (Number.isFinite(a) && !Number.isFinite(b)) return a
    if (!Number.isFinite(a) || !Number.isFinite(b)) return values[i]
    return a + ((b - a) * (glide - x[j])) / (x[j + 1] - x[j] || 1)
  }
  const readout = (v: number) =>
    Number.isFinite(v) ? `${formatValue ? formatValue(v) : v.toFixed(decimals)} ${unit}` : '—'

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
              <clipPath id={clipId}>
                <rect x={PAD.left} y={0} width={innerWidth} height={baseline + 6} />
              </clipPath>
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
            {dim.map(([from, to]) => (
              <rect
                key={`${from}-${to}`}
                x={sx(Math.max(from, x[0]))}
                y={PAD.top}
                width={Math.max(0, sx(Math.min(to, x[last])) - sx(Math.max(from, x[0])))}
                height={innerHeight}
                className="fill-muted/60"
              />
            ))}
            <g clipPath={xDomain ? `url(#${CSS.escape(clipId)})` : undefined}>
              <g transform={`translate(${sx(origin)} 0) scale(${kx} 1)`}>{lines}</g>
              {future !== undefined && future < x1 && (
                <>
                  <rect
                    x={sx(future)}
                    y={PAD.top}
                    width={Math.max(0, PAD.left + innerWidth - sx(future))}
                    height={innerHeight}
                    className="fill-panel"
                    opacity={0.65}
                  />
                  <line
                    x1={sx(future)}
                    x2={sx(future)}
                    y1={PAD.top}
                    y2={baseline}
                    className="stroke-hud/50"
                    strokeDasharray="3 3"
                  />
                </>
              )}
              {replaying && (
                <line
                  x1={sx(playhead)}
                  x2={sx(playhead)}
                  y1={PAD.top}
                  y2={baseline}
                  className={pinned ? 'stroke-hud' : 'stroke-muted-foreground/50'}
                  strokeWidth={1}
                />
              )}
              {crossAt !== null && (
                <line
                  x1={sx(crossAt)}
                  x2={sx(crossAt)}
                  y1={PAD.top}
                  y2={baseline}
                  className="stroke-hud"
                  strokeWidth={1}
                />
              )}
              {series
                .filter((s) => Number.isFinite(valueAt(s.values, marker)))
                .map((s) => (
                  <circle
                    key={s.key}
                    cx={sx(dotAt)}
                    cy={sy(valueAt(s.values, marker))}
                    r={4}
                    fill={s.color}
                    className="stroke-panel"
                    strokeWidth={2}
                  />
                ))}
            </g>
            <rect
              x={PAD.left}
              y={PAD.top}
              width={innerWidth}
              height={innerHeight}
              fill="transparent"
              className={onSelect ? 'cursor-pointer' : undefined}
              onPointerDown={onDown}
              onPointerMove={onMove}
              onPointerLeave={() => setHover(null)}
            />
          </svg>
        )}
        {hover !== null && (
          <div
            className="pointer-events-none absolute top-0 z-10 min-w-28 rounded-md border bg-popover px-2.5 py-1.5 shadow-lg"
            style={sx(crossAt!) > width / 2 ? { right: width - sx(crossAt!) + 10 } : { left: sx(crossAt!) + 10 }}
          >
            <div className="mb-0.5 font-mono text-[11px] text-muted-foreground">{formatX(crossAt ?? x[hover])}</div>
            {series.map((s) => (
              <div key={s.key} className="flex items-center gap-2 text-xs">
                <span className="h-0.5 w-3 rounded-full" style={{ background: s.color }} />
                <span className="font-mono font-semibold tabular-nums">{readout(valueAt(s.values, hover))}</span>
                {!single && <span className="text-muted-foreground">{s.label}</span>}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}

function runsOf(values: number[]) {
  const out: number[][] = []
  let run: number[] = []
  values.forEach((v, i) => {
    if (Number.isFinite(v)) run.push(i)
    else if (run.length) {
      out.push(run)
      run = []
    }
  })
  if (run.length) out.push(run)
  return out
}

function nearest(xs: number[], t: number) {
  let lo = 0
  let hi = xs.length - 1
  while (hi - lo > 1) {
    const mid = (lo + hi) >> 1
    if (xs[mid] <= t) lo = mid
    else hi = mid
  }
  return t - xs[lo] <= xs[hi] - t ? lo : hi
}

function indexBefore(xs: number[], t: number) {
  let lo = 0
  let hi = xs.length - 1
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1
    if (xs[mid] <= t) lo = mid
    else hi = mid - 1
  }
  return lo
}
