import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Ellipsis, LayoutDashboard, Plus, RotateCcw } from 'lucide-react'
import { useEffect, useMemo, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react'
import { PageHeader } from '@/components/app/page-header'
import { Timeline } from '@/components/dashboard/timeline'
import { TimePicker, type SessionRange } from '@/components/dashboard/time-picker'
import { WidgetCard } from '@/components/dashboard/widget'
import { WidgetEditor } from '@/components/dashboard/widget-editor'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { devicesQuery } from '@/lib/core'
import { sessionsQuery, sessionTitle } from '@/lib/sessions'
import { vehicleSignalsQuery } from '@/lib/signals'
import { decode, encode, timezones, type Timeframe } from '@/lib/timeframe'
import {
  exampleWidgets,
  gridColumns,
  gridGap,
  newWidgetId,
  normalizeWidget,
  rowHeight,
  type Widget,
} from '@/lib/widgets'
import { createCursor, CursorContext } from '@/hooks/use-cursor'
import { useOrg } from '@/hooks/use-org'
import { useCurrentVehicle } from '@/hooks/use-vehicle'

type Search = { t?: string; tz?: string }

export const Route = createFileRoute('/_app/$org/$vehicle/dashboard')({
  validateSearch: (s: Record<string, unknown>): Search => ({
    t: typeof s.t === 'string' && decode(s.t) ? s.t : undefined,
    tz: typeof s.tz === 'string' && timezones.some((z) => z.value === s.tz) ? s.tz : undefined,
  }),
  component: DashboardPage,
})

function DashboardPage() {
  const vehicle = useCurrentVehicle()
  return <Dashboard key={vehicle.id} />
}

const storageKey = (vehicleId: string) => `mapache.dashboard.${vehicleId}`

type Layout = { columns: number; widgets: Widget[] }

const isLayout = (v: unknown): v is Layout =>
  !!v &&
  typeof v === 'object' &&
  'widgets' in v &&
  Array.isArray(v.widgets) &&
  'columns' in v &&
  typeof v.columns === 'number'

function loadWidgets(vehicleId: string): Widget[] {
  try {
    const saved = localStorage.getItem(storageKey(vehicleId))
    if (saved) {
      const parsed: unknown = JSON.parse(saved)
      if (Array.isArray(parsed)) return (parsed as Widget[]).map((w) => normalizeWidget(w, 12))
      if (isLayout(parsed)) return parsed.widgets.map((w) => normalizeWidget(w, parsed.columns))
    }
  } catch {
    // A corrupt layout falls back to the examples.
  }
  return exampleWidgets
}

const blankWidget = (): Widget => ({
  id: newWidgetId(),
  title: '',
  kind: 'timeseries',
  width: 4,
  height: 5,
  queries: [{ name: 'a', expr: '' }],
})

function Dashboard() {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const tz = search.tz ?? 'local'

  const [widgets, setWidgets] = useState<Widget[]>(() => loadWidgets(vehicle.id))
  const [editing, setEditing] = useState<Widget | null>(null)

  useEffect(() => {
    const layout: Layout = { columns: gridColumns, widgets }
    localStorage.setItem(storageKey(vehicle.id), JSON.stringify(layout))
  }, [vehicle.id, widgets])

  const sessionPages = useInfiniteQuery(sessionsQuery(org.id, vehicle.id))
  const sessions: SessionRange[] = useMemo(
    () =>
      (sessionPages.data?.pages.flat() ?? []).map((s) => ({
        id: s.id,
        name: sessionTitle(s),
        from: Date.parse(s.started_at),
        to: Date.parse(s.ended_at),
      })),
    [sessionPages.data],
  )

  const signals = useQuery(vehicleSignalsQuery(org.id, vehicle.id))
  const signalNames = useMemo(() => (signals.data ?? []).map((s) => s.name).sort(), [signals.data])
  const devices = useQuery(devicesQuery(org.id))
  const deviceOptions = useMemo(() => (devices.data ?? []).map((d) => ({ id: d.id, name: d.name })), [devices.data])

  const fallback: Timeframe | null = sessionPages.isPending
    ? null
    : sessions[0]
      ? { kind: 'absolute', from: sessions[0].from, to: sessions[0].to }
      : { kind: 'relative', ms: 15 * 60_000, live: true }
  const tf = decode(search.t) ?? fallback
  const tfKey = tf ? encode(tf) : null

  const [cursor] = useState(createCursor)
  const freezing = useRef(false)
  useEffect(() => {
    if (freezing.current) {
      freezing.current = false
      return
    }
    cursor.set({ hover: null, playhead: null, playing: false })
  }, [cursor, tfKey])

  const setTf = (next: Timeframe) => navigate({ search: (prev) => ({ ...prev, t: encode(next) }), replace: true })
  const freeze = (next: Timeframe) => {
    freezing.current = true
    setTf(next)
  }
  const setTz = (next: string) =>
    navigate({ search: (prev) => ({ ...prev, tz: next === 'local' ? undefined : next }), replace: true })

  const save = (edited: Widget) => {
    const w = normalizeWidget(edited)
    setWidgets((ws) => (ws.some((x) => x.id === w.id) ? ws.map((x) => (x.id === w.id ? w : x)) : [...ws, w]))
    setEditing(null)
  }
  const [drag, setDrag] = useState<{ id: string; title: string; x: number; y: number } | null>(null)
  const swap = useRef({ target: null as string | null, at: 0 })
  const grid = useRef<HTMLDivElement>(null)
  const [overlayRows, setOverlayRows] = useState(0)

  const showGrid = (active: boolean) =>
    setOverlayRows(active && grid.current ? Math.ceil(grid.current.offsetHeight / (rowHeight + gridGap)) + 6 : 0)

  // startDrag reorders live while the pointer passes over other widgets. A
  // short pause after each move keeps widgets of different sizes from
  // swapping back and forth under a still pointer.
  function startDrag(e: ReactPointerEvent<HTMLElement>, w: Widget) {
    if (e.button !== 0 || (e.target as Element).closest('button, a, input, [role=separator]')) return
    const origin = { x: e.clientX, y: e.clientY }
    let started = false

    const move = (ev: PointerEvent) => {
      if (!started) {
        if (Math.hypot(ev.clientX - origin.x, ev.clientY - origin.y) < 5) return
        started = true
        showGrid(true)
        document.body.style.cursor = 'grabbing'
        document.body.classList.add('select-none')
      }
      setDrag({ id: w.id, title: w.title || 'Untitled', x: ev.clientX, y: ev.clientY })
      const over = document.elementFromPoint(ev.clientX, ev.clientY)?.closest<HTMLElement>('[data-widget]')
      const target = over?.dataset.widget
      if (!target || target === w.id) {
        swap.current.target = null
        return
      }
      const now = performance.now()
      if (target === swap.current.target || now - swap.current.at < 150) return
      swap.current = { target, at: now }
      setWidgets((ws) => {
        const from = ws.findIndex((x) => x.id === w.id)
        const to = ws.findIndex((x) => x.id === target)
        if (from < 0 || to < 0) return ws
        const next = [...ws]
        const [moved] = next.splice(from, 1)
        next.splice(to, 0, moved)
        return next
      })
    }
    const end = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', end)
      window.removeEventListener('pointercancel', end)
      document.body.style.cursor = ''
      document.body.classList.remove('select-none')
      swap.current = { target: null, at: 0 }
      setDrag(null)
      showGrid(false)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', end)
    window.addEventListener('pointercancel', end)
  }

  return (
    <CursorContext.Provider value={cursor}>
      <PageHeader title="Dashboard" scope="vehicle">
        {tf && <TimePicker value={tf} tz={tz} sessions={sessions} onChange={setTf} onTzChange={setTz} />}
        <Button size="sm" className="h-8" onClick={() => setEditing(blankWidget())}>
          <Plus />
          Add widget
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon" className="size-8" aria-label="Dashboard options">
              <Ellipsis />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-52">
            <DropdownMenuItem onSelect={() => setWidgets(exampleWidgets)}>
              <RotateCcw />
              Reset to examples
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </PageHeader>

      {tf && <Timeline orgId={org.id} vehicleId={vehicle.id} tf={tf} tz={tz} onFreeze={freeze} />}

      <div className="p-4 md:p-6">
        {widgets.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-3 rounded-xl border border-dashed py-20 text-center">
            <LayoutDashboard className="size-6 text-muted-foreground" />
            <p className="text-sm text-muted-foreground">This dashboard has no widgets.</p>
            <Button size="sm" onClick={() => setEditing(blankWidget())}>
              <Plus />
              Add widget
            </Button>
          </div>
        ) : !tf ? null : (
          <div ref={grid} className="relative grid auto-rows-[56px] grid-cols-1 gap-4 md:grid-cols-8">
            {overlayRows > 0 && (
              <div aria-hidden className="absolute inset-x-0 top-0 hidden auto-rows-[56px] grid-cols-8 gap-4 md:grid">
                {Array.from({ length: overlayRows * gridColumns }, (_, i) => (
                  <div key={i} className="rounded-md border border-dashed border-border bg-muted/30" />
                ))}
              </div>
            )}
            {widgets.map((w, i) => (
              <WidgetCard
                key={w.id}
                orgId={org.id}
                vehicleId={vehicle.id}
                widget={w}
                tf={tf}
                tz={tz}
                dragging={drag?.id === w.id}
                onDragStart={(e) => startDrag(e, w)}
                onResizing={showGrid}
                onResize={(size) => setWidgets((ws) => ws.map((x) => (x.id === w.id ? { ...x, ...size } : x)))}
                onEdit={() => setEditing(w)}
                onDuplicate={() =>
                  setWidgets((ws) => [
                    ...ws.slice(0, i + 1),
                    { ...w, id: newWidgetId(), title: `${w.title} copy` },
                    ...ws.slice(i + 1),
                  ])
                }
                onDelete={() => setWidgets((ws) => ws.filter((x) => x.id !== w.id))}
              />
            ))}
          </div>
        )}
      </div>

      {drag && (
        <div
          className="pointer-events-none fixed z-50 rounded-md border bg-popover px-3 py-1.5 text-sm font-medium text-popover-foreground shadow-md"
          style={{ left: drag.x + 12, top: drag.y + 12 }}
        >
          {drag.title}
        </div>
      )}

      {tf && (
        <WidgetEditor
          orgId={org.id}
          vehicleId={vehicle.id}
          widget={editing}
          tf={tf}
          tz={tz}
          signals={signalNames}
          devices={deviceOptions}
          onSave={save}
          onClose={() => setEditing(null)}
        />
      )}
    </CursorContext.Provider>
  )
}
