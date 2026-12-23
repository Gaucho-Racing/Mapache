import { useMemo, useRef } from 'react'
import { Panel } from '@/components/hud/panel'
import { useCanvas } from '../canvas'
import { PANEL_CHROME, POINTS, spanColor, timeAt } from '../kit'
import type { Query, Series } from '../query'
import { indexByName, interpolateAt } from '../sample'
import { useFrame } from '../store'
import { fromTime, spanEnd, visibleTimes, type Range } from '../view'
import { defineWidget, type WidgetProps } from '../widget'

type Params = { title?: string; latitude?: string; longitude?: string }
type Path = { lat: Series; lon: Series }

const PAD = 14
const DOT = 12

const names = (p: Params) => ({ lat: p.latitude ?? 'gps.latitude', lon: p.longitude ?? 'gps.longitude' })

function fit(paths: Path[], width: number, height: number) {
  let [south, north, west, east] = [Infinity, -Infinity, Infinity, -Infinity]
  for (const { lat, lon } of paths) {
    for (const v of lat.value) if (!Number.isNaN(v)) [south, north] = [Math.min(south, v), Math.max(north, v)]
    for (const v of lon.value) if (!Number.isNaN(v)) [west, east] = [Math.min(west, v), Math.max(east, v)]
  }
  if (!(north > south) || !(east > west)) return null
  // Flat enough at the size of a track.
  const squash = Math.cos((((north + south) / 2) * Math.PI) / 180)
  const k = Math.min((width - 2 * PAD) / ((east - west) * squash), (height - 2 * PAD) / (north - south))
  const left = (width - (east - west) * squash * k) / 2
  const top = (height - (north - south) * k) / 2
  return {
    x: (lon: number) => left + (lon - west) * squash * k,
    y: (lat: number) => top + (north - lat) * k,
  }
}

function Track({ view, params, data, size }: WidgetProps<Params>) {
  const width = size.width - 34
  const height = size.height - PANEL_CHROME
  const { whole, visible, project } = useMemo(() => {
    const { lat, lon } = names(params)
    const path = (index: number): Path | null => {
      const byName = indexByName<Series>(data.data[index])
      const [a, b] = [byName.get(lat), byName.get(lon)]
      return a && b && a.ts.length > 1 && a.ts.length === b.ts.length ? { lat: a, lon: b } : null
    }
    const whole = view.spans.map((_, i) => path(i * 2))
    const visible = view.spans.map((_, i) => path(i * 2 + 1))
    return {
      whole,
      visible,
      project: fit(
        whole.flatMap((p) => p ?? []),
        width,
        height,
      ),
    }
  }, [view.spans, params, data, width, height])

  const canvas = useCanvas(width, height, (ctx, color) => {
    if (!project) return
    ctx.lineJoin = 'round'
    ctx.lineCap = 'round'
    const line = (path: Path | null, stroke: string, thickness: number, within?: Range, shift = 0) => {
      if (!path) return
      ctx.strokeStyle = stroke
      ctx.lineWidth = thickness
      ctx.beginPath()
      let pen = false
      for (let i = 0; i < path.lat.ts.length; i++) {
        const x = path.lat.ts[i] + shift
        if (Number.isNaN(path.lat.value[i]) || (within && (x < within[0] || x > within[1]))) {
          pen = false
          continue
        }
        const [px, py] = [project.x(path.lon.value[i]), project.y(path.lat.value[i])]
        if (pen) ctx.lineTo(px, py)
        else ctx.moveTo(px, py)
        pen = true
      }
      ctx.stroke()
    }
    for (const path of whole) line(path, color('chart-axis'), 2)
    visible.forEach((path, i) => {
      const shift = fromTime(view, view.spans[i], 0)
      line(path, color(view.spans.length > 1 ? spanColor(i) : 'foreground'), 2.5, view.view, shift)
      for (const range of view.selection) line(path, color('hud'), 4, range, shift)
    })
  })

  const root = useRef<HTMLDivElement>(null)
  const cars = useRef<(HTMLSpanElement | null)[]>([])
  useFrame((frame) => {
    view.spans.forEach((_, i) => {
      const car = cars.current[i]
      if (!car) return
      const path = visible[i]
      const t = timeAt(view, i, frame.at)
      const lat = path && t !== null ? interpolateAt(path.lat, t) : null
      const lon = path && t !== null ? interpolateAt(path.lon, t) : null
      const shown = project !== null && lat !== null && lon !== null
      car.style.visibility = shown ? 'visible' : 'hidden'
      if (shown) car.style.transform = `translate(${project.x(lon) - DOT / 2}px, ${project.y(lat) - DOT / 2}px)`
    })
  }, root)

  const missing = !project && !data.pending
  return (
    <Panel title={params.title || 'Track'} meta={data.error ? 'Data unavailable' : undefined} className="h-full">
      <div ref={root} className="relative" style={{ height }}>
        <canvas
          ref={canvas}
          style={{ width, height }}
          role="img"
          aria-label="Path driven, with the car at the cursor"
        />
        {missing && <p className="absolute inset-0 text-sm text-muted-foreground">No GPS in this session.</p>}
        {view.spans.map((span, i) => (
          <span
            key={span.id}
            title={span.label}
            ref={(el) => {
              cars.current[i] = el
            }}
            className="invisible absolute top-0 left-0 rounded-full border-2 border-panel"
            style={{
              width: DOT,
              height: DOT,
              background: view.spans.length > 1 ? `var(--${spanColor(i)})` : 'var(--hud)',
            }}
          />
        ))}
      </div>
    </Panel>
  )
}

export const track = defineWidget<Params>({
  id: 'gr.track',
  version: '1.0.0',
  name: 'Track map',
  summary: 'The path driven, with the car at the cursor.',
  params: {
    type: 'object',
    properties: {
      title: { type: 'string', title: 'Title' },
      latitude: { type: 'string', format: 'signal', title: 'Latitude', default: 'gps.latitude' },
      longitude: { type: 'string', format: 'signal', title: 'Longitude', default: 'gps.longitude' },
    },
  },
  defaults: {},
  size: { w: 4, h: 5 },
  watch: ['spans', 'domain', 'view', 'selection'],
  data: (view, params) =>
    view.spans.flatMap((span): Query[] => {
      const { lat, lon } = names(params)
      const [from, to] = visibleTimes(view, span)
      const end = spanEnd(span, to)
      return [
        { kind: 'series', names: [lat, lon], from: span.t0, to: end, points: POINTS },
        { kind: 'series', names: [lat, lon], from, to, points: POINTS },
      ]
    }),
  views: [{ kinds: ['geo'], score: 1, params: () => ({}) }],
  Component: Track,
})
