import { useMemo, useRef } from 'react'
import { niceTicks } from '@/components/charts/scale'
import { Panel } from '@/components/hud/panel'
import { useCanvas } from '../canvas'
import {
  formatReading,
  formatSeconds,
  formatX,
  PANEL_CHROME,
  SECOND,
  setText,
  spanColor,
  timeAt,
  visibleSeries,
} from '../kit'
import type { CatalogSignal, Series, SessionEvent } from '../query'
import { indexAt, indexByName, readingAt } from '../sample'
import { useFrame } from '../store'
import { PLOT, plotWidth, scaleX } from '../plot'
import { TimeSurface } from '../time-surface'
import { fromTime, sessionTimes, type ViewState } from '../view'
import { defineWidget, type WidgetProps } from '../widget'

export type TracesParams = { title?: string; signals: string[]; moments?: boolean }

type Line = { id: string; span: number; signal: string; label: string; color: string; series: Series | undefined }
type Lane = { unit: string; lines: Line[]; range: [number, number] }

const AXIS = 18
const LANE_GAP = 6
const MAX_LINES = 4

// One recording: signals with the same unit share a lane and are told apart
// by color. Overlaid spans: one lane per signal, one color per span.
function buildLanes(
  view: ViewState,
  names: string[],
  catalog: Map<string, CatalogSignal>,
  spans: Map<string, Series>[],
) {
  const lanes: Lane[] = []
  const overlay = view.spans.length > 1
  for (const name of names) {
    const unit = catalog.get(name)?.unit ?? ''
    const label = catalog.get(name)?.label ?? name
    if (overlay) {
      const lines = view.spans.map((s, i) => ({
        id: `${name}/${s.id}`,
        span: i,
        signal: name,
        label: i === 0 ? `${label} · ${s.label}` : s.label,
        color: spanColor(i),
        series: spans[i]?.get(name),
      }))
      lanes.push({ unit, lines, range: [0, 1] })
      continue
    }
    const shared = unit && lanes.find((l) => l.unit === unit && l.lines.length < MAX_LINES)
    const lane = shared || { unit, lines: [], range: [0, 1] as [number, number] }
    if (!shared) lanes.push(lane)
    const color = spanColor(lane.lines.length)
    lane.lines.push({ id: name, span: 0, signal: name, label, color, series: spans[0]?.get(name) })
  }
  for (const lane of lanes) lane.range = valueRange(view, lane)
  return lanes
}

function valueRange(view: ViewState, lane: Lane): [number, number] {
  let lo = Infinity
  let hi = -Infinity
  for (const { series, span } of lane.lines) {
    if (!series) continue
    const from = timeOf(view, span, view.view[0])
    const to = timeOf(view, span, view.view[1])
    for (let i = Math.max(0, indexAt(series.ts, from)); i < series.ts.length && series.ts[i] <= to; i++) {
      const v = series.value[i]
      if (v < lo) lo = v
      if (v > hi) hi = v
    }
  }
  if (lo > hi) return [0, 1]
  const pad = (hi - lo) * 0.08 || Math.max(Math.abs(hi) * 0.05, 1)
  return [lo - pad, hi + pad]
}

// Unclamped, unlike toTime: lines run up to the edge of the window.
const timeOf = (view: ViewState, span: number, x: number) => x - fromTime(view, view.spans[span], 0)

// Steps that read well on a clock.
const TICKS = [0.01, 0.02, 0.05, 0.1, 0.2, 0.5, 1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600]
const tickSpacing = (rough: number) => TICKS.find((t) => t >= rough) ?? Math.ceil(rough / 3600) * 3600

function Traces({ view, params, data, size, emit }: WidgetProps<TracesParams>) {
  const lanes = useMemo(() => {
    const catalog = indexByName<CatalogSignal>(data.data[0])
    const spans = view.spans.map((_, i) => indexByName<Series>(data.data[2 + i]))
    return buildLanes(view, params.signals, catalog, spans)
  }, [view, params, data])
  const catalog = useMemo(() => indexByName<CatalogSignal>(data.data[0]), [data])
  const events = (data.data[1] as SessionEvent[] | undefined) ?? []

  const width = size.width - 34
  const height = size.height - PANEL_CHROME
  const laneHeight = (height - AXIS - LANE_GAP * (lanes.length - 1)) / lanes.length
  const laneTop = (i: number) => i * (laneHeight + LANE_GAP)

  const canvas = useCanvas(width, height, (ctx, color) => {
    const x = scaleX(view, width)
    const [a, b] = view.view
    const right = PLOT.left + plotWidth(width)
    const bottom = height - AXIS
    ctx.textBaseline = 'middle'

    ctx.save()
    ctx.beginPath()
    ctx.rect(PLOT.left, 0, plotWidth(width), bottom)
    ctx.clip()
    if (params.moments !== false && view.spans.length === 1) {
      for (const e of events) {
        if (e.kind === 'note') continue
        const from = x(fromTime(view, view.spans[0], e.t0))
        const to = x(fromTime(view, view.spans[0], e.t1))
        if (to < PLOT.left || from > right) continue
        ctx.globalAlpha = e.kind === 'alert' ? 0.3 : 0.1
        ctx.fillStyle = color(e.kind === 'alert' ? 'status-serious' : 'muted-foreground')
        ctx.fillRect(from, 0, Math.max(to - from, 1), bottom)
      }
    }
    ctx.globalAlpha = 0.18
    ctx.fillStyle = color('hud')
    for (const [from, to] of view.selection) ctx.fillRect(x(from), 0, x(to) - x(from), bottom)
    ctx.restore()

    const from = (a - base(view)) / SECOND
    const spacing = tickSpacing((b - a) / SECOND / Math.max(2, plotWidth(width) / 110))
    const decimals = spacing >= 1 ? 0 : spacing >= 0.1 ? 1 : 2
    const count = Math.floor((b - a) / SECOND / spacing) + 2
    const ticks = Array.from({ length: count }, (_, i) => (Math.floor(from / spacing) + i) * spacing)
    ctx.textAlign = 'center'
    for (const tick of ticks) {
      const at = x(tick * SECOND + base(view))
      if (at < PLOT.left || at > right) continue
      ctx.fillStyle = color('chart-grid')
      ctx.fillRect(at, 0, 1, bottom)
      ctx.fillStyle = color('subtle-foreground')
      ctx.fillText(formatSeconds(tick * SECOND, decimals), at, height - 7)
    }

    lanes.forEach((lane, i) => {
      const top = laneTop(i)
      const [lo, hi] = lane.range
      const y = (v: number) => top + laneHeight - ((v - lo) / (hi - lo)) * laneHeight
      ctx.textAlign = 'right'
      for (const tick of niceTicks(lo, hi, Math.max(1, Math.floor(laneHeight / 36)))) {
        if (tick < lo || tick > hi) continue
        ctx.fillStyle = color('chart-grid')
        ctx.fillRect(PLOT.left, y(tick), plotWidth(width), 1)
        ctx.fillStyle = color('subtle-foreground')
        ctx.fillText(String(tick), PLOT.left - 6, Math.min(Math.max(y(tick), top + 5), top + laneHeight - 5))
      }
      ctx.save()
      ctx.beginPath()
      ctx.rect(PLOT.left, top, plotWidth(width), laneHeight)
      ctx.clip()
      ctx.lineWidth = 1.5
      ctx.lineJoin = 'round'
      for (const line of lane.lines) {
        if (!line.series) continue
        const { ts, value } = line.series
        const shift = fromTime(view, view.spans[line.span], 0)
        const from = Math.max(0, indexAt(ts, a - shift))
        let pen = false
        ctx.beginPath()
        for (let k = from; k < ts.length; k++) {
          const v = value[k]
          if (Number.isNaN(v)) {
            pen = false
            continue
          }
          const px = x(ts[k] + shift)
          if (pen) ctx.lineTo(px, y(v))
          else ctx.moveTo(px, y(v))
          pen = true
          if (px > right) break
        }
        ctx.strokeStyle = color(line.color)
        ctx.stroke()
      }
      ctx.restore()
      ctx.fillStyle = color('chart-axis')
      ctx.fillRect(PLOT.left, top + laneHeight, plotWidth(width), 1)
    })
  })

  const root = useRef<HTMLDivElement>(null)
  const values = useRef(new Map<string, HTMLElement>())
  const clock = useRef<HTMLSpanElement>(null)
  useFrame((frame) => {
    setText(clock.current, formatX(view, frame.at, 2))
    for (const lane of lanes) {
      for (const line of lane.lines) {
        const t = timeAt(view, line.span, frame.at)
        const reading = t === null ? null : readingAt(line.series, undefined, t)
        setText(values.current.get(line.id), formatReading(catalog.get(line.signal), reading?.value))
      }
    }
  }, root)

  return (
    <Panel
      title={params.title || 'Traces'}
      meta={data.error ? 'Data unavailable' : <span ref={clock} />}
      className="h-full"
    >
      <div ref={root}>
        <TimeSurface view={view} width={width} height={height} emit={emit}>
          <canvas
            ref={canvas}
            style={{ width, height }}
            role="img"
            aria-label={`Traces of ${params.signals.join(', ')}`}
          />
          {lanes.map((lane, i) => (
            <div
              key={lane.lines[0].id}
              className="pointer-events-none absolute flex gap-x-3 overflow-hidden rounded bg-panel/70 px-1 font-mono text-[11px] whitespace-nowrap text-muted-foreground"
              style={{ top: laneTop(i) + 2, left: PLOT.left + 4, maxWidth: plotWidth(width) - 8 }}
            >
              {lane.lines.map((line) => (
                <span key={line.id} className="flex items-center gap-1.5">
                  <span className="h-0.5 w-2.5 rounded-full" style={{ background: `var(--${line.color})` }} />
                  {line.label}
                  <b
                    className="font-semibold text-foreground tabular-nums"
                    ref={(el) => {
                      if (el) values.current.set(line.id, el)
                      else values.current.delete(line.id)
                    }}
                  />
                </span>
              ))}
              {lane.unit}
            </div>
          ))}
        </TimeSurface>
      </div>
    </Panel>
  )
}

const base = (view: ViewState) => (view.domain === 'time' ? view.session.t0 : 0)

export const traces = defineWidget<TracesParams>({
  id: 'gr.traces',
  version: '1.0.0',
  name: 'Traces',
  summary: 'Signals over time. Drag to zoom, shift-drag to select.',
  params: {
    type: 'object',
    required: ['signals'],
    properties: {
      title: { type: 'string', title: 'Title' },
      signals: {
        type: 'array',
        title: 'Signals',
        minItems: 1,
        maxItems: 12,
        items: { type: 'string', format: 'signal' },
      },
      moments: { type: 'boolean', title: 'Shade moments and alerts', default: true },
    },
  },
  defaults: { signals: ['vdm.speed', 'pedals.apps1', 'pedals.brake_front'] },
  size: { w: 8, h: 5 },
  watch: ['spans', 'domain', 'view', 'selection'],
  data: (view, params) => {
    const [from, to] = sessionTimes(view)
    return [{ kind: 'catalog' }, { kind: 'events', from, to }, ...visibleSeries(view, params.signals)]
  },
  views: [{ kinds: ['numeric'], score: 1, params: (signal) => ({ signals: [signal] }) }],
  Component: Traces,
})
