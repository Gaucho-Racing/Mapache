import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Ellipsis, LayoutDashboard, Plus, RotateCcw } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { PageHeader } from '@/components/app/page-header'
import { TimePicker, type SessionRange } from '@/components/dashboard/time-picker'
import { WidgetCard } from '@/components/dashboard/widget'
import { WidgetEditor } from '@/components/dashboard/widget-editor'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { devicesQuery } from '@/lib/core'
import { sessionsQuery, sessionTitle } from '@/lib/sessions'
import { vehicleSignalsQuery } from '@/lib/signals'
import { decode, encode, timezones, type Timeframe } from '@/lib/timeframe'
import { exampleWidgets, newWidgetId, type Widget } from '@/lib/widgets'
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

function loadWidgets(vehicleId: string): Widget[] {
  try {
    const saved = localStorage.getItem(storageKey(vehicleId))
    if (saved) {
      const parsed: unknown = JSON.parse(saved)
      if (Array.isArray(parsed)) return parsed as Widget[]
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
  width: 6,
  height: 'md',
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
    localStorage.setItem(storageKey(vehicle.id), JSON.stringify(widgets))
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

  const setTf = (next: Timeframe) => navigate({ search: (prev) => ({ ...prev, t: encode(next) }), replace: true })
  const setTz = (next: string) =>
    navigate({ search: (prev) => ({ ...prev, tz: next === 'local' ? undefined : next }), replace: true })

  const save = (w: Widget) => {
    setWidgets((ws) => (ws.some((x) => x.id === w.id) ? ws.map((x) => (x.id === w.id ? w : x)) : [...ws, w]))
    setEditing(null)
  }
  const move = (i: number, direction: -1 | 1) =>
    setWidgets((ws) => {
      const next = [...ws]
      const j = i + direction
      if (j < 0 || j >= next.length) return ws
      ;[next[i], next[j]] = [next[j], next[i]]
      return next
    })

  return (
    <>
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
          <div className="grid grid-cols-1 gap-4 md:grid-cols-12">
            {widgets.map((w, i) => (
              <WidgetCard
                key={w.id}
                orgId={org.id}
                vehicleId={vehicle.id}
                widget={w}
                tf={tf}
                tz={tz}
                first={i === 0}
                last={i === widgets.length - 1}
                onEdit={() => setEditing(w)}
                onDuplicate={() =>
                  setWidgets((ws) => [
                    ...ws.slice(0, i + 1),
                    { ...w, id: newWidgetId(), title: `${w.title} copy` },
                    ...ws.slice(i + 1),
                  ])
                }
                onMove={(d) => move(i, d)}
                onDelete={() => setWidgets((ws) => ws.filter((x) => x.id !== w.id))}
              />
            ))}
          </div>
        )}
      </div>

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
    </>
  )
}
