import { ChevronRight } from 'lucide-react'
import { useMemo, useRef, useState } from 'react'
import { Panel } from '@/components/hud/panel'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { WidgetHost } from '../host'
import { formatReading, isStale, SECOND, setText, spanColor, timeAt, visibleReadings } from '../kit'
import type { CatalogSignal, Latest, Series } from '../query'
import { indexByName, readingAt } from '../sample'
import { useRuntime } from '../runtime'
import { useFrame } from '../store'
import { defineWidget, widgetForKind, type WidgetProps } from '../widget'

type Params = { title?: string }

const DETAIL_HEIGHT = 220

function formatAge(us: number) {
  if (us < SECOND) return `${Math.round(us / 1000)} ms`
  return us < 60 * SECOND ? `${(us / SECOND).toFixed(1)} s` : `${Math.floor(us / (60 * SECOND))} min`
}

function Snapshot({ view, params, data }: WidgetProps<Params>) {
  const { registry } = useRuntime()
  const [filter, setFilter] = useState('')
  const [open, setOpen] = useState<string | null>(null)
  const signals = useMemo(() => (data.data[0] as CatalogSignal[] | undefined) ?? [], [data])
  const spans = useMemo(
    () =>
      view.spans.map((_, i) => ({
        series: indexByName<Series>(data.data[1 + i * 2]),
        before: indexByName<Latest>(data.data[2 + i * 2]),
      })),
    [view.spans, data],
  )
  const text = filter.trim().toLowerCase()
  const shown = signals.filter((s) => `${s.name} ${s.label}`.toLowerCase().includes(text))

  const root = useRef<HTMLDivElement>(null)
  const cells = useRef(new Map<string, HTMLElement>())
  const cell = (id: string) => (el: HTMLElement | null) => {
    if (el) cells.current.set(id, el)
    else cells.current.delete(id)
  }
  useFrame((frame) => {
    const times = spans.map((_, i) => timeAt(view, i, frame.at))
    for (const signal of shown) {
      spans.forEach(({ series, before }, i) => {
        const t = times[i]
        const own = series.get(signal.name)
        const reading = t === null ? null : readingAt(own, before.get(signal.name), t)
        const el = cells.current.get(`${signal.name}/${i}`)
        setText(el, formatReading(signal, reading?.value))
        el?.toggleAttribute('data-stale', reading !== null && t !== null && isStale(signal, own, reading.ts, t))
        if (i === 0)
          setText(cells.current.get(`${signal.name}/age`), reading && t !== null ? formatAge(t - reading.ts) : '–')
      })
    }
  }, root)

  return (
    <Panel
      title={params.title || 'Snapshot'}
      meta={data.error ? 'Data unavailable' : `${shown.length} signals`}
      className="h-full"
      bodyClassName="flex min-h-0 flex-col gap-2 px-0 pb-0"
    >
      <div className="px-4">
        <Input
          type="search"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder="Filter signals"
          aria-label="Filter signals"
          className="h-8"
        />
      </div>
      <div ref={root} className="min-h-0 flex-1 overflow-y-auto border-t">
        {view.spans.length > 1 && (
          <div className="flex justify-end gap-3 border-b px-4 py-1 text-[11px] text-muted-foreground">
            {view.spans.map((s, i) => (
              <span key={s.id} className="flex items-center gap-1.5">
                <span className="h-0.5 w-2.5" style={{ background: `var(--${spanColor(i)})` }} />
                {s.label}
              </span>
            ))}
          </div>
        )}
        <ul className="divide-y">
          {shown.map((signal) => {
            const expanded = open === signal.name
            const detail = expanded ? widgetForKind(registry, signal.kind) : null
            return (
              <li key={signal.name}>
                <button
                  type="button"
                  aria-expanded={expanded}
                  onClick={() => setOpen(expanded ? null : signal.name)}
                  className="flex w-full items-center gap-2 px-4 py-1.5 text-left hover:bg-muted/50"
                >
                  <ChevronRight
                    className={cn('size-3.5 shrink-0 text-subtle-foreground', expanded && 'rotate-90')}
                    aria-hidden
                  />
                  <span className="min-w-0 flex-1 truncate text-sm" title={signal.name}>
                    {signal.label}
                  </span>
                  {view.spans.map((s, i) => (
                    <b
                      key={s.id}
                      ref={cell(`${signal.name}/${i}`)}
                      className="font-mono text-sm font-semibold tabular-nums data-stale:text-subtle-foreground"
                    />
                  ))}
                  <span className="w-10 font-mono text-[11px] text-muted-foreground">{signal.unit}</span>
                  <span
                    ref={cell(`${signal.name}/age`)}
                    className="w-12 text-right font-mono text-[11px] text-subtle-foreground tabular-nums"
                  />
                </button>
                {detail && (
                  <div className="px-2 pb-2">
                    <WidgetHost use={detail.use} params={detail.params(signal.name)} height={DETAIL_HEIGHT} />
                  </div>
                )}
              </li>
            )
          })}
        </ul>
      </div>
    </Panel>
  )
}

export const snapshot = defineWidget<Params>({
  id: 'gr.snapshot',
  version: '1.0.0',
  name: 'Snapshot',
  summary: 'Every signal at the cursor and how old it is. Expand one to see it over time.',
  params: { type: 'object', properties: { title: { type: 'string', title: 'Title' } } },
  defaults: {},
  size: { w: 4, h: 6 },
  watch: ['spans', 'domain', 'view'],
  // shortcut: loads every signal, page through them once a vehicle has more
  // than a few hundred.
  data: (view) => [{ kind: 'catalog' }, ...visibleReadings(view, ['*'])],
  Component: Snapshot,
})
