import { useMemo, useRef } from 'react'
import { Panel } from '@/components/hud/panel'
import { formatReading, isStale, setText, spanColor, timeAt, visibleReadings } from '../kit'
import type { CatalogSignal, Latest, Series } from '../query'
import { indexAt, indexByName, readingAt } from '../sample'
import { useFrame } from '../store'
import { fromTime, type ViewState } from '../view'
import { defineWidget, type WidgetProps } from '../widget'

type Params = { title?: string; signals: string[] }

// Only the visible window is loaded, so a selection reaching past it has no
// average rather than a partial one.
function selectionAverage(view: ViewState, span: number, series: Series | undefined) {
  const inView = view.selection.every(([a, b]) => a >= view.view[0] && b <= view.view[1])
  if (!series || !view.selection.length || !inView) return null
  const shift = fromTime(view, view.spans[span], 0)
  let sum = 0
  let count = 0
  for (const [a, b] of view.selection) {
    for (let i = Math.max(0, indexAt(series.ts, a - shift)); i < series.ts.length && series.ts[i] + shift <= b; i++) {
      if (series.ts[i] + shift < a || Number.isNaN(series.value[i])) continue
      sum += series.value[i]
      count++
    }
  }
  return count ? sum / count : null
}

function Values({ view, params, data }: WidgetProps<Params>) {
  const catalog = useMemo(() => indexByName<CatalogSignal>(data.data[0]), [data])
  const tiles = useMemo(
    () =>
      params.signals.map((name) => ({
        name,
        readings: view.spans.map((span, i) => {
          const series = indexByName<Series>(data.data[1 + i * 2]).get(name)
          const before = indexByName<Latest>(data.data[2 + i * 2]).get(name)
          return {
            id: `${name}/${span.id}`,
            span: i,
            series,
            before,
            average: data.pending ? null : selectionAverage(view, i, series),
          }
        }),
      })),
    [view, params, data],
  )

  const root = useRef<HTMLDivElement>(null)
  const values = useRef(new Map<string, HTMLElement>())
  useFrame((frame) => {
    for (const tile of tiles) {
      const signal = catalog.get(tile.name)
      for (const r of tile.readings) {
        const el = values.current.get(r.id)
        const t = timeAt(view, r.span, frame.at)
        const reading = t === null ? null : readingAt(r.series, r.before, t)
        setText(el, formatReading(signal, reading?.value))
        el?.toggleAttribute('data-stale', reading !== null && t !== null && isStale(signal, r.series, reading.ts, t))
      }
    }
  }, root)

  return (
    <Panel
      title={params.title || 'Values'}
      meta={data.error ? 'Data unavailable' : undefined}
      className="h-full"
      bodyClassName="min-h-0 overflow-y-auto"
    >
      <div
        ref={root}
        className="grid grid-cols-[repeat(auto-fill,minmax(7.5rem,1fr))] gap-px overflow-hidden rounded-lg border bg-border"
      >
        {tiles.map((tile) => {
          const signal = catalog.get(tile.name)
          return (
            <div key={tile.name} className="bg-panel px-3 py-2">
              <div className="truncate text-xs text-muted-foreground" title={tile.name}>
                {signal?.label ?? tile.name}
              </div>
              {tile.readings.map((r) => (
                <div key={r.id} className="flex items-baseline gap-1.5">
                  {view.spans.length > 1 && (
                    <span
                      className="h-0.5 w-2.5 self-center"
                      title={view.spans[r.span].label}
                      style={{ background: `var(--${spanColor(r.span)})` }}
                    />
                  )}
                  <span
                    className="font-display text-lg font-semibold tabular-nums data-stale:text-subtle-foreground"
                    ref={(el) => {
                      if (el) values.current.set(r.id, el)
                      else values.current.delete(r.id)
                    }}
                  />
                  <span className="font-mono text-[10px] text-muted-foreground">{signal?.unit}</span>
                  {r.average !== null && signal?.kind === 'numeric' && (
                    <span className="ml-auto font-mono text-[10px] text-muted-foreground">
                      avg {formatReading(signal, r.average)}
                    </span>
                  )}
                </div>
              ))}
            </div>
          )
        })}
      </div>
    </Panel>
  )
}

export const values = defineWidget<Params>({
  id: 'gr.values',
  version: '1.0.0',
  name: 'Values',
  summary: 'Chosen signals at the cursor, with averages over a selection.',
  params: {
    type: 'object',
    required: ['signals'],
    properties: {
      title: { type: 'string', title: 'Title' },
      signals: {
        type: 'array',
        title: 'Signals',
        minItems: 1,
        maxItems: 24,
        items: { type: 'string', format: 'signal' },
      },
    },
  },
  defaults: { signals: ['vdm.speed', 'pedals.apps1', 'pedals.brake_front'] },
  size: { w: 3, h: 4 },
  watch: ['spans', 'domain', 'view', 'selection'],
  data: (view, params) => [{ kind: 'catalog' }, ...visibleReadings(view, params.signals)],
  Component: Values,
})
