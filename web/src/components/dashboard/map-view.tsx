import mapboxgl from 'mapbox-gl'
import 'mapbox-gl/dist/mapbox-gl.css'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useWidth } from '@/components/charts/scale'
import type { Plot } from '@/components/query/charts'
import { useIsDark } from '@/lib/theme'
import { formatInstant } from '@/lib/timeframe'
import type { MapStyle } from '@/lib/widgets'

const token = import.meta.env.VITE_MAPBOX_ACCESS_TOKEN as string | undefined
const ramp = Array.from({ length: 7 }, (_, i) => `var(--seq-${i + 1})`)
const PAD = 28
const TILE = 512
const MAX_ZOOM = 18
const MIN_SPAN_METERS = 400
const EARTH_METERS = 40_075_016
const UNITS = 10_000

// Positions are kept in Web Mercator world units (0..1 on both axes), the
// projection Mapbox draws in, so the drawn route always lines up with the
// basemap under it.
type Fix = { mx: number; my: number; v: number; t: number }
type Point = { x: number; y: number; v: number; t: number }
type Camera = { cx: number; cy: number; zoom: number }

const mercX = (lon: number) => (lon + 180) / 360
const mercY = (lat: number) => (1 - Math.log(Math.tan(Math.PI / 4 + (lat * Math.PI) / 360)) / Math.PI) / 2
const lonOf = (mx: number) => mx * 360 - 180
const latOf = (my: number) => (Math.atan(Math.sinh(Math.PI * (1 - 2 * my))) * 180) / Math.PI

function fit(fixes: Fix[], width: number, height: number): Camera | null {
  if (fixes.length === 0 || width <= PAD * 2 || height <= PAD * 2) return null
  let [x0, x1, y0, y1] = [Infinity, -Infinity, Infinity, -Infinity]
  for (const f of fixes) {
    x0 = Math.min(x0, f.mx)
    x1 = Math.max(x1, f.mx)
    y0 = Math.min(y0, f.my)
    y1 = Math.max(y1, f.my)
  }
  const cy = (y0 + y1) / 2
  const minSpan = MIN_SPAN_METERS / (EARTH_METERS * Math.cos((latOf(cy) * Math.PI) / 180))
  const scale = Math.min(
    (width - PAD * 2) / Math.max(x1 - x0, minSpan),
    (height - PAD * 2) / Math.max(y1 - y0, minSpan),
  )
  return { cx: (x0 + x1) / 2, cy, zoom: Math.min(MAX_ZOOM, Math.log2(scale / TILE)) }
}

// useEased glides the camera toward its target, so following a replay pans
// and zooms smoothly instead of jumping each time the window gains a fix.
function useEased(target: Camera | null) {
  const [camera, setCamera] = useState(target)
  const current = useRef(target)
  useEffect(() => {
    if (!target) return
    if (!current.current) {
      current.current = target
      setCamera(target)
      return
    }
    let frame = 0
    let last = performance.now()
    const tick = (now: number) => {
      const c = current.current!
      const k = 1 - Math.exp(-(now - last) / 180)
      last = now
      const next = {
        cx: c.cx + (target.cx - c.cx) * k,
        cy: c.cy + (target.cy - c.cy) * k,
        zoom: c.zoom + (target.zoom - c.zoom) * k,
      }
      const scale = TILE * 2 ** next.zoom
      const done =
        Math.abs(next.cx - target.cx) * scale < 0.3 &&
        Math.abs(next.cy - target.cy) * scale < 0.3 &&
        Math.abs(next.zoom - target.zoom) < 0.002
      current.current = done ? target : next
      setCamera(current.current)
      if (!done) frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(frame)
  }, [target])
  return target ? camera : null
}

export function MapView({
  plot,
  height,
  unit,
  tz,
  format,
  mapStyle = 'track',
  cursor,
  onCursor,
  window,
  now,
}: {
  plot: Plot
  height: number
  unit?: string
  tz: string
  format: (v: number) => string
  mapStyle?: MapStyle
  cursor?: number | null
  onCursor?: (ms: number | null) => void
  window?: [number, number] | null
  now?: number | null
}) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [localHover, setLocalHover] = useState<Point | null>(null)
  const synced = cursor !== undefined && onCursor !== undefined
  const [lat, lon, color] = plot.series
  const basemap = mapStyle !== 'track' && token ? mapStyle : null

  const route = useMemo(() => {
    if (!lat || !lon) return null
    const fixes: Fix[] = []
    for (let i = 0; i < plot.x.length; i++) {
      const a = lat.values[i]
      const o = lon.values[i]
      if (Number.isFinite(a) && Number.isFinite(o))
        fixes.push({ mx: mercX(o), my: mercY(a), v: color?.values[i] ?? Number.NaN, t: plot.x[i] })
    }
    if (fixes.length < 2) return null
    let [vmin, vmax, ox, oy, ex, ey] = [Infinity, -Infinity, Infinity, Infinity, -Infinity, -Infinity]
    for (const f of fixes) {
      if (Number.isFinite(f.v)) {
        vmin = Math.min(vmin, f.v)
        vmax = Math.max(vmax, f.v)
      }
      ox = Math.min(ox, f.mx)
      oy = Math.min(oy, f.my)
      ex = Math.max(ex, f.mx)
      ey = Math.max(ey, f.my)
    }
    const colored = vmin !== Infinity
    const bin = (v: number) =>
      colored && Number.isFinite(v) ? Math.min(6, Math.floor(((v - vmin) / (vmax - vmin || 1)) * 7)) : -1
    const units = UNITS / Math.max(ex - ox, ey - oy, 1e-12)
    const points: Point[] = fixes.map((f) => ({ x: (f.mx - ox) * units, y: (f.my - oy) * units, v: f.v, t: f.t }))
    const gap = plot.stepMs * 6
    return {
      fixes,
      points,
      times: fixes.map((f) => f.t),
      runs: runsOf(points, gap, bin),
      bin,
      gap,
      origin: { x: ox, y: oy },
      units,
      vmin: colored ? vmin : 0,
      vmax: colored ? vmax : 0,
      colored,
    }
  }, [lat, lon, color, plot.x, plot.stepMs])

  // The window slides every frame, but the fixes inside it only change when
  // it crosses one, so everything derived from them is keyed on that span.
  const span = route && window ? spanOf(route.times, window[0] - route.gap, window[1] + route.gap) : ''
  const highlight = useMemo(() => {
    if (!route || !span) return null
    const [i0, i1] = span.split(':').map(Number)
    return { fixes: route.fixes.slice(i0, i1), runs: runsOf(route.points.slice(i0, i1), route.gap, route.bin) }
  }, [route, span])

  const focus = highlight && highlight.fixes.length > 0 ? highlight.fixes : route?.fixes
  const targetKey = useMemo(() => {
    const c = focus ? fit(focus, width, height) : null
    return c ? `${c.cx}:${c.cy}:${c.zoom}` : ''
  }, [focus, width, height])
  const target = useMemo(() => {
    if (!targetKey) return null
    const [cx, cy, zoom] = targetKey.split(':').map(Number)
    return { cx, cy, zoom }
  }, [targetKey])
  const camera = useEased(target)

  const view =
    route && camera
      ? (() => {
          const scale = TILE * 2 ** camera.zoom
          return {
            k: scale / route.units,
            tx: width / 2 + (route.origin.x - camera.cx) * scale,
            ty: height / 2 + (route.origin.y - camera.cy) * scale,
          }
        })()
      : null
  const toScreen = (p: Point | null | undefined): Point | null =>
    p && view ? { ...p, x: view.tx + p.x * view.k, y: view.ty + p.y * view.k } : null

  function onMove(e: React.MouseEvent<SVGSVGElement>) {
    if (!route || !view) return
    const box = e.currentTarget.getBoundingClientRect()
    const ux = (e.clientX - box.left - view.tx) / view.k
    const uy = (e.clientY - box.top - view.ty) / view.k
    let best: Point | null = null
    let bestD = (24 / view.k) ** 2
    for (const p of route.points) {
      const d = (p.x - ux) ** 2 + (p.y - uy) ** 2
      if (d < bestD) {
        bestD = d
        best = p
      }
    }
    if (synced) onCursor(best ? best.t : null)
    else setLocalHover(best)
  }

  const hover = toScreen(
    synced ? (cursor == null || !route ? null : pointAt(route.points, route.times, cursor, route.gap)) : localHover,
  )
  const car =
    route && now != null && now !== cursor ? toScreen(pointAt(route.points, route.times, now, route.gap)) : null
  const first = toScreen(route?.points[0])
  const last = toScreen(route?.points[route.points.length - 1])
  const layers = useMemo(
    () =>
      route
        ? [route.runs, highlight?.runs].map(
            (runs, layer) =>
              runs && (
                <g key={layer} opacity={layer === 0 && highlight ? 0.3 : 1}>
                  {basemap &&
                    runs.map((r, i) => (
                      <path
                        key={`c${i}`}
                        d={r.d}
                        fill="none"
                        className="stroke-panel"
                        strokeOpacity={0.8}
                        strokeWidth={6}
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        vectorEffect="non-scaling-stroke"
                      />
                    ))}
                  {runs.map((r, i) => (
                    <path
                      key={i}
                      d={r.d}
                      fill="none"
                      stroke={r.bin < 0 ? 'var(--muted-foreground)' : ramp[r.bin]}
                      strokeWidth={3}
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      vectorEffect="non-scaling-stroke"
                    />
                  ))}
                </g>
              ),
          )
        : null,
    [route, highlight, basemap],
  )

  return (
    <div className="space-y-2">
      <div ref={ref} className="relative overflow-hidden rounded-lg" style={{ height }}>
        {!route ? (
          <div className="flex h-full items-center justify-center text-sm text-muted-foreground">
            {lat && lon ? 'No positions in this range.' : 'Add latitude and longitude queries.'}
          </div>
        ) : (
          <>
            {basemap && camera && <Basemap mapStyle={basemap} camera={camera} />}
            <svg
              width={width}
              height={height}
              className="absolute inset-0"
              role="img"
              aria-label="Route"
              onMouseMove={onMove}
              onMouseLeave={() => (synced ? onCursor(null) : setLocalHover(null))}
            >
              {view && <g transform={`translate(${view.tx} ${view.ty}) scale(${view.k})`}>{layers}</g>}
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
              {car && <circle cx={car.x} cy={car.y} r={5} className="fill-hud stroke-panel" strokeWidth={2} />}
              {hover && <circle cx={hover.x} cy={hover.y} r={5} className="fill-hud stroke-panel" strokeWidth={2} />}
            </svg>
          </>
        )}
        {hover && (
          <div
            className="pointer-events-none absolute z-10 rounded-md border bg-popover px-2 py-1 text-xs text-popover-foreground shadow-md"
            style={{
              left: Math.max(0, Math.min(hover.x + 10, width - 140)),
              top: Math.min(height - 44, Math.max(0, hover.y - 36)),
            }}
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

// Basemap draws Mapbox tiles under the route. The camera is driven entirely
// by the widget, so the map takes no input of its own.
function Basemap({ mapStyle, camera }: { mapStyle: Exclude<MapStyle, 'track'>; camera: Camera }) {
  const container = useRef<HTMLDivElement>(null)
  const map = useRef<mapboxgl.Map | null>(null)
  const dark = useIsDark()
  const initial = useRef({ camera, dark })

  useEffect(() => {
    if (!container.current) return
    const { camera: c, dark: d } = initial.current
    const m = new mapboxgl.Map({
      container: container.current,
      accessToken: token,
      style: mapStyle === 'satellite' ? 'mapbox://styles/mapbox/standard-satellite' : 'mapbox://styles/mapbox/standard',
      config: {
        basemap:
          mapStyle === 'satellite'
            ? { lightPreset: 'day', showPointOfInterestLabels: false, showTransitLabels: false }
            : {
                theme: 'monochrome',
                lightPreset: d ? 'night' : 'day',
                show3dObjects: false,
                showPointOfInterestLabels: false,
                showTransitLabels: false,
              },
      },
      center: [lonOf(c.cx), latOf(c.cy)],
      zoom: c.zoom,
      interactive: false,
      attributionControl: false,
      projection: 'mercator',
    })
    m.addControl(new mapboxgl.AttributionControl({ compact: true }), 'bottom-right')
    const resizer = new ResizeObserver(() => m.resize())
    resizer.observe(container.current)
    map.current = m
    return () => {
      resizer.disconnect()
      map.current = null
      m.remove()
    }
  }, [mapStyle])

  useEffect(() => {
    map.current?.jumpTo({ center: [lonOf(camera.cx), latOf(camera.cy)], zoom: camera.zoom })
  }, [camera])

  useEffect(() => {
    const m = map.current
    if (!m || mapStyle !== 'streets') return
    const apply = () => m.setConfigProperty('basemap', 'lightPreset', dark ? 'night' : 'day')
    if (m.isStyleLoaded()) apply()
    else m.once('style.load', apply)
  }, [dark, mapStyle])

  return (
    <div className="absolute inset-0">
      <div ref={container} className="size-full" />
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

function spanOf(times: number[], from: number, to: number) {
  let i0 = 0
  while (i0 < times.length && times[i0] < from) i0++
  let i1 = i0
  while (i1 < times.length && times[i1] <= to) i1++
  return `${i0}:${i1}`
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
