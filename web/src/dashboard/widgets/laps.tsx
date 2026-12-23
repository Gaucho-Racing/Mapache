import { useMemo, useRef } from 'react'
import type { TimingClass } from '@/components/dashboard/mock-data'
import { Panel } from '@/components/hud/panel'
import { TimingValue } from '@/components/hud/timing'
import { Checkbox } from '@/components/ui/checkbox'
import { cn } from '@/lib/utils'
import { comparedLaps, formatLap, lapSpan, SECOND, spanColor, timeAt, toggleLap } from '../kit'
import type { Lap } from '../query'
import { useFrame } from '../store'
import { fromTime, MAX_SPANS, sessionTimes } from '../view'
import { defineWidget, type WidgetProps } from '../widget'

type Params = { title?: string }

const COMPACT_WIDTH = 440

// Each time against the best so far, the way a timing screen shows it.
function classify(times: number[]): TimingClass[] {
  const best = Math.min(...times)
  let previous = Infinity
  return times.map((t) => {
    const timing = t === best ? 'best' : t < previous ? 'personal' : 'slower'
    previous = Math.min(previous, t)
    return timing
  })
}

function Laps({ view, params, data, size, emit }: WidgetProps<Params>) {
  const laps = data.data[0] as Lap[] | undefined
  const rows = useMemo(() => {
    if (!laps?.length) return []
    const times = laps.map((l) => l.t1 - l.t0)
    const best = Math.min(...times)
    const timing = classify(times)
    const sectors = laps[0].sectors.map((_, k) => classify(laps.map((l) => l.sectors[k] ?? Infinity)))
    return laps.map((lap, i) => ({
      lap,
      time: times[i],
      gap: times[i] - best,
      timing: timing[i],
      sectors: lap.sectors.map((time, k) => ({ time, timing: sectors[k]?.[i] ?? null })),
    }))
  }, [laps])

  const root = useRef<HTMLDivElement>(null)
  const body = useRef<HTMLTableSectionElement>(null)
  useFrame((frame) => {
    const now = view.spans.map((_, i) => timeAt(view, i, frame.at))
    rows.forEach(({ lap }, i) => {
      const row = body.current?.rows[i]
      row?.toggleAttribute(
        'data-current',
        now.some((t) => t !== null && t >= lap.t0 && t < lap.t1),
      )
    })
  }, root)

  const compared = comparedLaps(view)
  const compact = size.width < COMPACT_WIDTH
  const selected = (lap: Lap) =>
    view.spans.length === 1 &&
    view.selection.some(
      ([a, b]) => fromTime(view, view.spans[0], lap.t1) > a && fromTime(view, view.spans[0], lap.t0) < b,
    )

  return (
    <Panel
      title={params.title || 'Laps'}
      meta={
        data.error ? 'Data unavailable' : compared.length ? `${compared.length} of ${MAX_SPANS} compared` : undefined
      }
      className="h-full"
      bodyClassName="flex min-h-0 flex-col px-0 pb-0"
    >
      <div ref={root} className="min-h-0 flex-1 overflow-auto">
        {rows.length === 0 ? (
          <p className="px-4 text-sm text-muted-foreground">
            {data.pending ? 'Loading laps…' : 'No timed laps in this session.'}
          </p>
        ) : (
          <table className="w-full font-mono text-sm tabular-nums">
            <thead className="sticky top-0 bg-panel">
              <tr className="border-y text-left text-xs text-muted-foreground">
                <th className="py-1.5 pl-4">
                  <span className="sr-only">Compare</span>
                </th>
                <th className="px-2 py-1.5 font-medium">Lap</th>
                <th className="px-2 py-1.5 font-medium">Time</th>
                <th className="px-2 py-1.5 font-medium">Gap</th>
                {!compact &&
                  rows[0].sectors.map((_, k) => (
                    <th key={k} className="px-2 py-1.5 font-medium">
                      S{k + 1}
                    </th>
                  ))}
              </tr>
            </thead>
            <tbody ref={body} className="divide-y">
              {rows.map(({ lap, time, gap, timing, sectors }) => {
                const index = compared.findIndex((s) => s.id === lapSpan(lap).id)
                const toggle = toggleLap(view, lap)
                return (
                  <tr
                    key={lap.number}
                    className={cn('hover:bg-muted/50 data-current:bg-hud/10', selected(lap) && 'bg-muted/60')}
                  >
                    <td
                      className="py-1 pl-4"
                      style={index >= 0 ? { boxShadow: `inset 3px 0 var(--${spanColor(index)})` } : undefined}
                    >
                      <Checkbox
                        checked={index >= 0}
                        disabled={!toggle}
                        aria-label={`Compare lap ${lap.number}`}
                        onCheckedChange={() => toggle && emit(toggle)}
                      />
                    </td>
                    <td className="px-2 py-1">
                      <button
                        type="button"
                        className="text-hud hover:underline"
                        aria-label={`Show lap ${lap.number}`}
                        onClick={() => emit({ type: 'focus', t0: lap.t0, t1: lap.t1 })}
                      >
                        {lap.number}
                      </button>
                    </td>
                    <td className="px-2 py-1">
                      <TimingValue value={formatLap(time)} timing={timing} className="font-semibold" />
                    </td>
                    <td className="px-2 py-1 text-muted-foreground">{gap ? `+${(gap / SECOND).toFixed(2)}` : '–'}</td>
                    {!compact &&
                      sectors.map((s, k) => (
                        <td key={k} className="px-2 py-1">
                          <TimingValue value={(s.time / SECOND).toFixed(2)} timing={s.timing} />
                        </td>
                      ))}
                  </tr>
                )
              })}
            </tbody>
          </table>
        )}
      </div>
      <div className="flex gap-4 border-t px-4 py-2 text-xs text-muted-foreground">
        <Legend className="bg-timing-best">Fastest</Legend>
        <Legend className="bg-timing-personal">Improved</Legend>
        <Legend className="bg-timing-slower">Slower</Legend>
      </div>
    </Panel>
  )
}

function Legend({ className, children }: { className: string; children: string }) {
  return (
    <span className="flex items-center gap-1.5">
      <span className={cn('h-0.5 w-3', className)} />
      {children}
    </span>
  )
}

export const laps = defineWidget<Params>({
  id: 'gr.laps',
  version: '1.0.0',
  name: 'Laps',
  summary: 'Lap and sector times. Pick a lap to show it, tick laps to compare them.',
  params: { type: 'object', properties: { title: { type: 'string', title: 'Title' } } },
  defaults: {},
  size: { w: 4, h: 5 },
  watch: ['spans', 'domain', 'selection'],
  data: (view) => {
    const [from, to] = sessionTimes(view)
    return [{ kind: 'laps', from, to }]
  },
  Component: Laps,
})
