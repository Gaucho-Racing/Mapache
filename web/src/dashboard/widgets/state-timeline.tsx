import { useMemo, useRef } from 'react'
import { Panel } from '@/components/hud/panel'
import { useCanvas } from '../canvas'
import { formatReading, PANEL_CHROME, setText, spanColor, timeAt, visibleReadings } from '../kit'
import type { CatalogSignal, Latest, Series } from '../query'
import { indexAt, indexByName, readingAt } from '../sample'
import { useFrame } from '../store'
import { PLOT, plotWidth, scaleX } from '../plot'
import { TimeSurface } from '../time-surface'
import { fromTime, spanEnd } from '../view'
import { defineWidget, type WidgetProps } from '../widget'

type Params = { title?: string; signals: string[] }

const ROW = 40

function StateTimeline({ view, params, data, size, emit }: WidgetProps<Params>) {
  const catalog = useMemo(() => indexByName<CatalogSignal>(data.data[0]), [data])
  const rows = useMemo(
    () =>
      params.signals.flatMap((name) =>
        view.spans.map((span, i) => ({
          id: `${name}/${span.id}`,
          name,
          span: i,
          series: indexByName<Series>(data.data[1 + i * 2]).get(name),
          before: indexByName<Latest>(data.data[2 + i * 2]).get(name),
        })),
      ),
    [view, params, data],
  )
  const width = size.width - 34
  const height = Math.max(size.height - PANEL_CHROME, rows.length * ROW)

  const canvas = useCanvas(width, height, (ctx, color) => {
    const x = scaleX(view, width)
    const [a, b] = view.view
    ctx.textBaseline = 'middle'
    ctx.save()
    ctx.beginPath()
    ctx.rect(PLOT.left, 0, plotWidth(width), height)
    ctx.clip()
    rows.forEach((row, r) => {
      if (!row.series) return
      const { ts, value } = row.series
      const top = r * ROW + 18
      const shift = fromTime(view, view.spans[row.span], 0)
      let k = indexAt(ts, a - shift)
      let state = k >= 0 ? value[k] : (row.before?.value ?? NaN)
      const span = view.spans[row.span]
      const right = Math.min(PLOT.left + plotWidth(width), x(spanEnd(span, Infinity) + shift))
      let start = Math.max(PLOT.left, x(span.t0 + shift))
      const block = (until: number) => {
        if (!Number.isNaN(state) && until > start) {
          ctx.fillStyle = color(`seq-${2 + (Math.abs(Math.round(state)) % 5)}`)
          ctx.fillRect(start, top, Math.max(until - start - 1, 1), ROW - 22)
        }
        start = until
      }
      for (k++; k < ts.length && ts[k] + shift <= b; k++) {
        if (value[k] === state || (Number.isNaN(value[k]) && Number.isNaN(state))) continue
        block(x(ts[k] + shift))
        state = value[k]
      }
      block(right)
    })
    ctx.globalAlpha = 0.18
    ctx.fillStyle = color('hud')
    for (const [from, to] of view.selection) ctx.fillRect(x(from), 0, x(to) - x(from), height)
    ctx.restore()
  })

  const root = useRef<HTMLDivElement>(null)
  const values = useRef(new Map<string, HTMLElement>())
  useFrame((frame) => {
    for (const row of rows) {
      const t = timeAt(view, row.span, frame.at)
      const reading = t === null ? null : readingAt(row.series, row.before, t)
      setText(values.current.get(row.id), formatReading(catalog.get(row.name), reading?.value))
    }
  }, root)

  return (
    <Panel
      title={params.title || 'State timeline'}
      meta={data.error ? 'Data unavailable' : undefined}
      className="h-full"
      bodyClassName="min-h-0 overflow-y-auto"
    >
      <div ref={root}>
        <TimeSurface view={view} width={width} height={height} emit={emit}>
          <canvas
            ref={canvas}
            style={{ width, height }}
            role="img"
            aria-label={`States of ${params.signals.join(', ')}`}
          />
          {rows.map((row, r) => (
            <div
              key={row.id}
              className="pointer-events-none absolute flex items-center gap-2 text-xs text-muted-foreground"
              style={{ top: r * ROW, left: PLOT.left }}
            >
              {view.spans.length > 1 && (
                <span className="h-0.5 w-2.5" style={{ background: `var(--${spanColor(row.span)})` }} />
              )}
              {catalog.get(row.name)?.label ?? row.name}
              {view.spans.length > 1 && ` · ${view.spans[row.span].label}`}
              <b
                className="font-mono font-semibold text-foreground"
                ref={(el) => {
                  if (el) values.current.set(row.id, el)
                  else values.current.delete(row.id)
                }}
              />
            </div>
          ))}
        </TimeSurface>
      </div>
    </Panel>
  )
}

export const stateTimeline = defineWidget<Params>({
  id: 'gr.state-timeline',
  version: '1.0.0',
  name: 'State timeline',
  summary: 'When modes and flags changed.',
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
    },
  },
  defaults: { signals: ['dash.driver_mode', 'bcu.imd_ok'] },
  size: { w: 6, h: 3 },
  watch: ['spans', 'domain', 'view', 'selection'],
  data: (view, params) => [{ kind: 'catalog' }, ...visibleReadings(view, params.signals)],
  views: [{ kinds: ['enum', 'bool'], score: 1, params: (signal) => ({ signals: [signal] }) }],
  Component: StateTimeline,
})
