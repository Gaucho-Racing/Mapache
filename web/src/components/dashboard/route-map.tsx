import { useMemo, useState } from 'react'
import { useWidth } from '@/components/charts/scale'
import type { Plot } from '@/components/query/charts'
import { formatInstant } from '@/lib/timeframe'

const ramp = Array.from({ length: 7 }, (_, i) => `var(--seq-${i + 1})`)
const PAD = 14

type Point = { x: number; y: number; v: number; t: number }

export function RouteMap({
  plot,
  height,
  unit,
  tz,
  format,
  cursor,
  onCursor,
  window,
}: {
  plot: Plot
  height: number
  unit?: string
  tz: string
  format: (v: number) => string
  cursor?: number | null
  onCursor?: (ms: number | null) => void
  window?: [number, number] | null
}) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [localHover, setLocalHover] = useState<Point | null>(null)
  const synced = cursor !== undefined && onCursor !== undefined
  const [lat, lon, color] = plot.series

  const route = useMemo(() => {
    if (!lat || !lon || width === 0) return null
    const raw: { lat: number; lon: number; v: number; t: number }[] = []
    for (let i = 0; i < plot.x.length; i++) {
      const a = lat.values[i]
      const o = lon.values[i]
      if (Number.isFinite(a) && Number.isFinite(o))
        raw.push({ lat: a, lon: o, v: color?.values[i] ?? Number.NaN, t: plot.x[i] })
    }
    if (raw.length < 2) return null
    const k = Math.cos((raw.reduce((s, p) => s + p.lat, 0) / raw.length) * (Math.PI / 180))
    const xs = raw.map((p) => p.lon * k)
    const ys = raw.map((p) => -p.lat)
    const [x0, x1] = [Math.min(...xs), Math.max(...xs)]
    const [y0, y1] = [Math.min(...ys), Math.max(...ys)]
    const scale = Math.min((width - PAD * 2) / (x1 - x0 || 1), (height - PAD * 2) / (y1 - y0 || 1))
    const ox = (width - (x1 - x0) * scale) / 2
    const oy = (height - (y1 - y0) * scale) / 2
    const points: Point[] = raw.map((p, i) => ({
      x: ox + (xs[i] - x0) * scale,
      y: oy + (ys[i] - y0) * scale,
      v: p.v,
      t: p.t,
    }))

    const finite = points.map((p) => p.v).filter(Number.isFinite)
    const vmin = finite.length ? Math.min(...finite) : 0
    const vmax = finite.length ? Math.max(...finite) : 0
    const bin = (v: number) =>
      Number.isFinite(v) ? Math.min(6, Math.floor(((v - vmin) / (vmax - vmin || 1)) * 7)) : -1

    const gap = plot.stepMs * 6
    return { points, runs: runsOf(points, gap, bin), bin, gap, vmin, vmax, colored: finite.length > 0 }
  }, [lat, lon, color, plot.x, plot.stepMs, width, height])

  function onMove(e: React.MouseEvent<SVGSVGElement>) {
    if (!route) return
    const box = e.currentTarget.getBoundingClientRect()
    const mx = e.clientX - box.left
    const my = e.clientY - box.top
    let best: Point | null = null
    let bestD = 24 * 24
    for (const p of route.points) {
      const d = (p.x - mx) ** 2 + (p.y - my) ** 2
      if (d < bestD) {
        bestD = d
        best = p
      }
    }
    if (synced) onCursor(best ? best.t : null)
    else setLocalHover(best)
  }

  const times = useMemo(() => route?.points.map((p) => p.t) ?? [], [route])
  const hover = synced
    ? cursor === null || !route
      ? null
      : pointAt(route.points, times, cursor, route.gap)
    : localHover
  const inWindow =
    route && window
      ? runsOf(
          route.points.filter((p) => p.t >= window[0] - route.gap && p.t <= window[1] + route.gap),
          route.gap,
          route.bin,
        )
      : null
  const first = route?.points[0]
  const last = route?.points[route.points.length - 1]

  return (
    <div className="space-y-2">
      <div ref={ref} className="relative" style={{ height }}>
        {!route ? (
          <div className="flex h-full items-center justify-center text-sm text-muted-foreground">
            {lat && lon ? 'No positions in this range.' : 'Add latitude and longitude queries.'}
          </div>
        ) : (
          <svg
            width={width}
            height={height}
            className="absolute inset-0"
            role="img"
            aria-label="Route"
            onMouseMove={onMove}
            onMouseLeave={() => (synced ? onCursor(null) : setLocalHover(null))}
          >
            {[route.runs, inWindow].map(
              (runs, layer) =>
                runs && (
                  <g key={layer} opacity={layer === 0 && inWindow ? 0.2 : 1}>
                    {runs.map((r, i) => (
                      <path
                        key={i}
                        d={r.d}
                        fill="none"
                        stroke={r.bin < 0 ? 'var(--muted-foreground)' : ramp[r.bin]}
                        strokeWidth={3}
                        strokeLinecap="round"
                        strokeLinejoin="round"
                      />
                    ))}
                  </g>
                ),
            )}
            {first && (
              <circle cx={first.x} cy={first.y} r={5} className="fill-panel stroke-foreground" strokeWidth={2} />
            )}
            {last && (
              <rect
                x={last.x - 4.5}
                y={last.y - 4.5}
                width={9}
                height={9}
                rx={2}
                className="fill-foreground stroke-panel"
                strokeWidth={2}
              />
            )}
            {hover && <circle cx={hover.x} cy={hover.y} r={5} className="fill-hud stroke-panel" strokeWidth={2} />}
          </svg>
        )}
        {hover && (
          <div
            className="pointer-events-none absolute z-10 rounded-md border bg-popover px-2 py-1 text-xs text-popover-foreground shadow-md"
            style={{ left: Math.min(hover.x + 10, width - 140), top: Math.max(0, hover.y - 36) }}
          >
            <div className="font-mono text-muted-foreground tabular-nums">{formatInstant(hover.t, tz, false)}</div>
            {Number.isFinite(hover.v) && (
              <div className="font-mono font-medium tabular-nums">
                {format(hover.v)} {unit}
              </div>
            )}
          </div>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
        <span className="flex items-center gap-1.5">
          <svg width="10" height="10" aria-hidden>
            <circle cx="5" cy="5" r="3.5" className="fill-panel stroke-foreground" strokeWidth={1.5} />
          </svg>
          Start
        </span>
        <span className="flex items-center gap-1.5">
          <svg width="10" height="10" aria-hidden>
            <rect x="1.5" y="1.5" width="7" height="7" rx="1.5" className="fill-foreground" />
          </svg>
          End
        </span>
        {route?.colored && color && (
          <span className="ml-auto flex items-center gap-1.5 font-mono tabular-nums">
            {format(route.vmin)}
            <span className="flex h-2 overflow-hidden rounded-sm">
              {ramp.map((c) => (
                <span key={c} className="w-3" style={{ background: c }} />
              ))}
            </span>
            {format(route.vmax)} {unit}
          </span>
        )}
      </div>
    </div>
  )
}

function runsOf(points: Point[], gap: number, bin: (v: number) => number) {
  const runs: { bin: number; d: string }[] = []
  for (let i = 1; i < points.length; i++) {
    const a = points[i - 1]
    const b = points[i]
    if (b.t - a.t > gap) continue
    const k = bin(b.v)
    const last = runs[runs.length - 1]
    const seg = `${b.x.toFixed(1)},${b.y.toFixed(1)}`
    if (last && last.bin === k && last.d.endsWith(`${a.x.toFixed(1)},${a.y.toFixed(1)}`)) last.d += ` L${seg}`
    else runs.push({ bin: k, d: `M${a.x.toFixed(1)},${a.y.toFixed(1)} L${seg}` })
  }
  return runs
}

// pointAt places the cursor between the two fixes around it, so the marker
// glides along the route instead of jumping from fix to fix.
function pointAt(points: Point[], times: number[], t: number, gap: number): Point | null {
  if (points.length === 0 || t < times[0] - gap || t > times[times.length - 1] + gap) return null
  let lo = 0
  let hi = times.length - 1
  while (hi - lo > 1) {
    const mid = (lo + hi) >> 1
    if (times[mid] <= t) lo = mid
    else hi = mid
  }
  const a = points[lo]
  const b = points[hi]
  if (t <= a.t || b.t - a.t > gap) return t - a.t <= b.t - t ? a : b
  if (t >= b.t) return b
  const f = (t - a.t) / (b.t - a.t)
  const v = Number.isFinite(a.v) && Number.isFinite(b.v) ? a.v + (b.v - a.v) * f : a.v
  return { x: a.x + (b.x - a.x) * f, y: a.y + (b.y - a.y) * f, v, t }
}
