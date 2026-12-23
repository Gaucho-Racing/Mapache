import { CircleGauge, CornerUpRight, MessageSquareText, OctagonMinus, type LucideIcon } from 'lucide-react'
import { useMemo, useRef, useState } from 'react'
import { StatusIcon, StatusLabel } from '@/components/dashboard/status'
import { Panel } from '@/components/hud/panel'
import { cn } from '@/lib/utils'
import { formatSeconds, timeAt } from '../kit'
import type { EventKind, SessionEvent } from '../query'
import { useFrame } from '../store'
import { fromTime, sessionTimes, spanEnd, visibleTimes, type ViewState } from '../view'
import { defineWidget, type AnyWidget, type JSONSchema, type WidgetProps } from '../widget'

type Params = { title?: string; notes?: boolean }

const kinds: Record<EventKind, { label: string; icon: LucideIcon | null }> = {
  alert: { label: 'Alerts', icon: null },
  note: { label: 'Notes', icon: MessageSquareText },
  brake: { label: 'Braking', icon: OctagonMinus },
  corner: { label: 'Cornering', icon: CornerUpRight },
  throttle: { label: 'Throttle', icon: CircleGauge },
}

type ListProps = WidgetProps<Params> & { title: string; include: EventKind[]; empty: string; inView: boolean }

function EventList({ view, params, data, emit, title, include, empty, inView }: ListProps) {
  const [kind, setKind] = useState<EventKind | null>(null)
  const all = data.data[0] as SessionEvent[] | undefined
  const events = useMemo(() => (all ?? []).filter((e) => include.includes(e.kind)), [all, include])
  const windows = inView ? view.spans.map((s) => visibleTimes(view, s)) : null
  const scoped = events.filter((e) => !windows || windows.some(([a, b]) => e.t1 >= a && e.t0 <= b))
  const shown = scoped.filter((e) => !kind || e.kind === kind)

  const root = useRef<HTMLUListElement>(null)
  useFrame((frame) => {
    const now = view.spans.map((_, i) => timeAt(view, i, frame.at))
    shown.forEach((e, i) =>
      root.current?.children[i]?.toggleAttribute(
        'data-current',
        now.some((t) => t !== null && t >= e.t0 && t <= e.t1),
      ),
    )
  }, root)

  const selected = (e: SessionEvent) =>
    view.spans.some((s) =>
      view.selection.some(
        ([a, b]) =>
          e.t0 >= s.t0 && e.t0 <= spanEnd(s, Infinity) && fromTime(view, s, e.t1) >= a && fromTime(view, s, e.t0) <= b,
      ),
    )

  return (
    <Panel
      title={params.title || title}
      meta={data.error ? 'Data unavailable' : `${shown.length}${inView ? ' in view' : ''}`}
      className="h-full"
      bodyClassName="flex min-h-0 flex-col px-0 pb-0"
    >
      {include.length > 1 && (
        <div className="flex flex-wrap gap-1 px-4 pb-2" role="group" aria-label="Kind">
          {[null, ...include].map((k) => (
            <button
              key={k ?? 'all'}
              type="button"
              aria-pressed={kind === k}
              onClick={() => setKind(k)}
              className="rounded-md border px-2 py-0.5 text-xs text-muted-foreground aria-pressed:border-hud aria-pressed:text-foreground"
            >
              {k ? kinds[k].label : 'All'}{' '}
              <span className="font-mono">{k ? scoped.filter((e) => e.kind === k).length : scoped.length}</span>
            </button>
          ))}
        </div>
      )}
      {shown.length === 0 && (
        <p className="px-4 text-sm text-muted-foreground">{data.pending ? 'Loading events…' : empty}</p>
      )}
      <ul ref={root} className="min-h-0 flex-1 divide-y overflow-y-auto border-t">
        {shown.map((e) => (
          <li key={e.id} className={cn('data-current:bg-hud/10', selected(e) && 'bg-muted/60')}>
            <button
              type="button"
              className="flex w-full items-start gap-3 px-4 py-2 text-left hover:bg-muted/50"
              onClick={() => emit({ type: 'focus', t0: e.t0, t1: e.t1, select: true })}
            >
              <EventIcon event={e} />
              <span className="min-w-0 flex-1 text-sm">
                {e.title}
                <span className="flex gap-2 text-[11px] text-muted-foreground">
                  {e.severity && <StatusLabel severity={e.severity} />}
                  {e.source}
                </span>
              </span>
              <span className="text-right font-mono text-[11px] text-muted-foreground tabular-nums">
                {eventTime(view, e)}
                <span className="block text-subtle-foreground">{e.lap ? `Lap ${e.lap}` : 'Out of lap'}</span>
              </span>
            </button>
          </li>
        ))}
      </ul>
    </Panel>
  )
}

const eventTime = (view: ViewState, e: SessionEvent) => formatSeconds(e.t0 - view.session.t0)

function EventIcon({ event }: { event: SessionEvent }) {
  if (event.kind === 'alert') return <StatusIcon severity={event.severity ?? 'warning'} className="mt-0.5" />
  const Icon = kinds[event.kind].icon!
  return <Icon className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-label={kinds[event.kind].label} />
}

const title: Record<string, JSONSchema> = { title: { type: 'string', title: 'Title' } }

const shared = {
  version: '1.0.0',
  defaults: {},
  data: (view: ViewState) => {
    const [from, to] = sessionTimes(view)
    return [{ kind: 'events' as const, from, to }]
  },
}

const MOMENTS: EventKind[] = ['brake', 'corner', 'throttle']
const ALERTS: EventKind[] = ['alert']
const ALERTS_AND_NOTES: EventKind[] = ['alert', 'note']
const EVERYTHING: EventKind[] = ['alert', 'note', ...MOMENTS]

export const moments: AnyWidget = defineWidget<Params>({
  ...shared,
  id: 'gr.moments',
  name: 'Moments',
  summary: 'Heavy braking, hard cornering and full throttle in the visible window.',
  params: { type: 'object', properties: title },
  size: { w: 4, h: 4 },
  watch: ['spans', 'domain', 'view', 'selection'],
  Component: (props) => (
    <EventList {...props} title="Moments" include={MOMENTS} empty="No moments in this view." inView />
  ),
})

export const alerts: AnyWidget = defineWidget<Params>({
  ...shared,
  id: 'gr.alerts',
  name: 'Alerts',
  summary: 'Faults and warnings from the whole session.',
  params: {
    type: 'object',
    properties: { ...title, notes: { type: 'boolean', title: 'Include notes', default: false } },
  },
  size: { w: 4, h: 4 },
  watch: ['spans', 'domain', 'selection'],
  Component: (props) => (
    <EventList
      {...props}
      title="Alerts"
      include={props.params.notes ? ALERTS_AND_NOTES : ALERTS}
      empty="No alerts in this session."
      inView={false}
    />
  ),
})

export const eventLog: AnyWidget = defineWidget<Params>({
  ...shared,
  id: 'gr.event-log',
  name: 'Event log',
  summary: 'Alerts, notes and moments in the visible window, in order.',
  params: { type: 'object', properties: title },
  size: { w: 4, h: 5 },
  watch: ['spans', 'domain', 'view', 'selection'],
  Component: (props) => (
    <EventList {...props} title="Event log" include={EVERYTHING} empty="No events in this view." inView />
  ),
})
