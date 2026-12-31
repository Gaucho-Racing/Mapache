import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import {
  Archive,
  ArchiveRestore,
  Copy,
  Ellipsis,
  History,
  LayoutDashboard,
  Lock,
  Pencil,
  Plus,
  UserPen,
} from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import {
  EditingAccessDialog,
  HistoryDialog,
  NewDashboardDialog,
  RenameDashboardDialog,
} from '@/components/dashboard/dashboard-dialogs'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Timeline } from '@/components/dashboard/timeline'
import { TimePicker, type SessionRange } from '@/components/dashboard/time-picker'
import { WidgetCard } from '@/components/dashboard/widget'
import { WidgetEditor } from '@/components/dashboard/widget-editor'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { ApiError } from '@/lib/api'
import { devicesQuery, displayName, meQuery, membersQuery } from '@/lib/core'
import {
  canCreateDashboards,
  canManageEditing,
  dashboardKeys,
  dashboardQuery,
  lastDashboard,
  loadDraft,
  rememberDashboard,
  sameWidgets,
  storeDraft,
  useSaveDashboard,
  useSetDashboardArchived,
  widgetsOf,
  type Dashboard as DashboardModel,
} from '@/lib/dashboards'
import { sessionsQuery, sessionTitle } from '@/lib/sessions'
import { universalNames, vehicleSignalsQuery } from '@/lib/signals'
import { decode, encode, pin, timezones, type Timeframe } from '@/lib/timeframe'
import { gridColumns, gridGap, newWidgetId, normalizeWidget, rowHeight, type Widget } from '@/lib/widgets'
import { createCursor, CursorContext } from '@/hooks/use-cursor'
import { useAccess, useOrg } from '@/hooks/use-org'
import { useCurrentVehicle } from '@/hooks/use-vehicle'

type Search = { t?: string; tz?: string }

export const Route = createFileRoute('/_app/$org/$vehicle/dashboards/$dashboard')({
  validateSearch: (s: Record<string, unknown>): Search => ({
    t: typeof s.t === 'string' && decode(s.t) ? s.t : undefined,
    tz: typeof s.tz === 'string' && timezones.some((z) => z.value === s.tz) ? s.tz : undefined,
  }),
  component: DashboardPage,
})

function DashboardPage() {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const { dashboard: id } = Route.useParams()
  const query = useQuery(dashboardQuery(org.id, id))
  const missing = query.error instanceof ApiError && query.error.status === 404

  useEffect(() => {
    if (query.data) rememberDashboard(org.id, query.data.id)
    else if (missing && lastDashboard(org.id) === id) rememberDashboard(org.id, null)
  }, [org.id, id, query.data, missing])

  if (!query.data) {
    return (
      <>
        <PageHeader title={query.isPending ? '' : 'Not found'} scope="vehicle" parent={<DashboardsLink />} />
        {!query.isPending && (
          <div className="flex flex-col items-center gap-3 px-4 py-24 text-center">
            <span className="flex size-10 items-center justify-center rounded-lg border bg-panel text-muted-foreground">
              <LayoutDashboard className="size-4" />
            </span>
            <h2 className="font-medium">{missing ? 'Dashboard not found' : 'Could not load this dashboard'}</h2>
            {missing ? (
              <p className="max-w-sm text-sm text-muted-foreground">
                It doesn&apos;t exist, or it&apos;s someone else&apos;s personal dashboard.
              </p>
            ) : (
              <FormError error={query.error} />
            )}
            <Button size="sm" variant="outline" asChild>
              <Link to="/$org/$vehicle/dashboards" params={{ org: org.slug, vehicle: vehicle.slug }}>
                All dashboards
              </Link>
            </Button>
          </div>
        )}
      </>
    )
  }
  return <Dashboard key={`${vehicle.id}:${query.data.id}`} dashboard={query.data} />
}

function DashboardsLink() {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  return (
    <Link
      to="/$org/$vehicle/dashboards"
      params={{ org: org.slug, vehicle: vehicle.slug }}
      className="truncate text-muted-foreground hover:text-foreground"
    >
      Dashboards
    </Link>
  )
}

const blankWidget = (): Widget => ({
  id: newWidgetId(),
  title: '',
  kind: 'timeseries',
  width: 4,
  height: 5,
  queries: [{ name: 'a', expr: '' }],
})

function Dashboard({ dashboard }: { dashboard: DashboardModel }) {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const tz = search.tz ?? 'local'
  const access = useAccess(org.id)
  const me = useQuery(meQuery).data?.entity_id
  const archived = dashboard.archived_at !== null
  const readOnly = archived || !dashboard.can_edit
  const manageable = canManageEditing(dashboard, me, access.can)
  const creatable = canCreateDashboards(access.can)
  const members = useQuery(membersQuery(org.id))
  const creator = members.data?.find((m) => m.entity_id === dashboard.created_by)

  const draft = useDraft(dashboard, readOnly)
  const { widgets, setWidgets, dirty } = draft
  const [editing, setEditing] = useState<Widget | null>(null)
  const [dialog, setDialog] = useState<'rename' | 'history' | 'duplicate' | 'archive' | 'access' | null>(null)
  const save = useSaveDashboard(org.id)
  const client = useQueryClient()
  const setArchived = useSetDashboardArchived(org.id)
  const problem = save.error ?? setArchived.error

  const open = (id: string) =>
    navigate({
      to: '/$org/$vehicle/dashboards/$dashboard',
      params: (prev) => ({ ...prev, dashboard: id }),
      search: (prev) => prev,
    })

  // Saving replaces whatever is current; when someone saved since these
  // changes started, the banner says so first. A save that races another one
  // is refused, and refetching then shows that banner.
  function commit() {
    save.mutate(
      { id: dashboard.id, widgets, baseVersion: dashboard.version },
      {
        onError: () => void client.invalidateQueries({ queryKey: dashboardKeys.one(org.id, dashboard.id) }),
        onSuccess: (saved) => draft.saved(saved.version),
      },
    )
  }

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
  const signalNames = useMemo(
    () => [...universalNames, ...(signals.data ?? []).map((s) => s.name).sort()],
    [signals.data],
  )
  const devices = useQuery(devicesQuery(org.id))
  const deviceOptions = useMemo(() => (devices.data ?? []).map((d) => ({ id: d.id, name: d.name })), [devices.data])

  const fallback: Timeframe | null = sessionPages.isPending
    ? null
    : sessions[0]
      ? { kind: 'absolute', from: sessions[0].from, to: sessions[0].to }
      : { kind: 'relative', ms: 15 * 60_000 }
  const tf = decode(search.t) ?? fallback
  const tfKey = tf ? encode(tf) : null

  const [pinnedAt, setPinnedAt] = useState(Date.now)
  const view = useMemo(() => (tf ? pin(tf, pinnedAt) : null), [tf, pinnedAt])

  const [cursor] = useState(createCursor)
  useEffect(() => {
    cursor.set({ hover: null, playhead: null, playing: false })
  }, [cursor, tfKey, pinnedAt])

  const setTf = (next: Timeframe) => {
    const key = encode(next)
    setPinnedAt(Date.now())
    if (key !== tfKey) void navigate({ search: (prev) => ({ ...prev, t: key }), replace: true })
  }
  const setTz = (next: string) =>
    navigate({ search: (prev) => ({ ...prev, tz: next === 'local' ? undefined : next }), replace: true })

  const saveWidget = (edited: Widget) => {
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
      <PageHeader title={dashboard.title} scope="vehicle" parent={<DashboardsLink />}>
        {tf && <TimePicker value={tf} tz={tz} sessions={sessions} onChange={setTf} onTzChange={setTz} />}
        {dirty && (
          <>
            <Button variant="ghost" size="sm" className="h-8" onClick={() => draft.discard()}>
              Discard
            </Button>
            <Button size="sm" className="h-8" disabled={save.isPending} onClick={commit}>
              Save
            </Button>
          </>
        )}
        {!readOnly && (
          <Button
            variant={dirty ? 'outline' : 'default'}
            size="sm"
            className="h-8"
            onClick={() => setEditing(blankWidget())}
          >
            <Plus />
            Add widget
          </Button>
        )}
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon" className="size-8" aria-label="Dashboard options">
              <Ellipsis />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-56">
            {!readOnly && (
              <DropdownMenuItem onSelect={() => setDialog('rename')}>
                <Pencil />
                Rename
              </DropdownMenuItem>
            )}
            {creatable && (
              <DropdownMenuItem onSelect={() => setDialog('duplicate')}>
                <Copy />
                Duplicate
              </DropdownMenuItem>
            )}
            <DropdownMenuItem onSelect={() => setDialog('history')}>
              <History />
              Version history
            </DropdownMenuItem>
            {manageable && !archived && (
              <DropdownMenuItem onSelect={() => setDialog('access')}>
                <UserPen />
                Editing access
              </DropdownMenuItem>
            )}
            {dashboard.can_edit && (
              <>
                <DropdownMenuSeparator />
                {archived ? (
                  <DropdownMenuItem onSelect={() => setArchived.mutate({ id: dashboard.id, archived: false })}>
                    <ArchiveRestore />
                    Unarchive
                  </DropdownMenuItem>
                ) : (
                  <DropdownMenuItem variant="destructive" onSelect={() => setDialog('archive')}>
                    <Archive />
                    Archive
                  </DropdownMenuItem>
                )}
              </>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      </PageHeader>

      {(archived || !dashboard.can_edit || problem || draft.behind) && (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b bg-panel px-4 py-2 text-sm md:px-6">
          {problem ? (
            <FormError error={problem} />
          ) : archived ? (
            <span className="text-muted-foreground">This dashboard is archived. Unarchive it to make changes.</span>
          ) : draft.behind ? (
            <span className="text-muted-foreground">
              Someone saved a newer version since you started these changes. Saving replaces it, and it stays in version
              history.
            </span>
          ) : (
            <span className="flex items-center gap-2 text-muted-foreground">
              <Lock className="size-3.5" />
              {!creatable
                ? 'You can view dashboards. Ask an admin for permission to create and edit them.'
                : `Only ${creator ? displayName(creator) : 'its creator'} and the people they chose can edit this. Duplicate it to make your own.`}
            </span>
          )}
          {archived && dashboard.can_edit && (
            <button
              type="button"
              className="text-hud hover:underline"
              onClick={() => setArchived.mutate({ id: dashboard.id, archived: false })}
            >
              Unarchive
            </button>
          )}
          {problem && dirty && (
            <button type="button" className="text-hud hover:underline" onClick={() => draft.discard()}>
              Discard my changes
            </button>
          )}
        </div>
      )}

      {view && (
        <Timeline
          orgId={org.id}
          vehicleId={vehicle.id}
          tf={view}
          tz={tz}
          onSelect={(from, to) => setTf({ kind: 'absolute', from, to })}
        />
      )}

      <div className="p-4 md:p-6">
        {widgets.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-3 rounded-xl border border-dashed py-20 text-center">
            <LayoutDashboard className="size-6 text-muted-foreground" />
            <p className="text-sm text-muted-foreground">This dashboard has no widgets.</p>
            {!readOnly && (
              <Button size="sm" onClick={() => setEditing(blankWidget())}>
                <Plus />
                Add widget
              </Button>
            )}
          </div>
        ) : !view ? null : (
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
                tf={view}
                tz={tz}
                readOnly={readOnly}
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

      {view && (
        <WidgetEditor
          orgId={org.id}
          vehicleId={vehicle.id}
          widget={editing}
          tf={view}
          tz={tz}
          signals={signalNames}
          devices={deviceOptions}
          onSave={saveWidget}
          onClose={() => setEditing(null)}
        />
      )}
      <RenameDashboardDialog
        dashboard={dialog === 'rename' ? dashboard : null}
        onOpenChange={(o) => !o && setDialog(null)}
      />
      <EditingAccessDialog
        dashboard={dialog === 'access' ? dashboard : null}
        onOpenChange={(o) => !o && setDialog(null)}
      />
      <NewDashboardDialog
        open={dialog === 'duplicate'}
        onOpenChange={(o) => !o && setDialog(null)}
        copy={{ title: dashboard.title, widgets }}
        onCreated={(d) => {
          setDialog(null)
          open(d.id)
        }}
      />
      <HistoryDialog
        dashboard={dashboard}
        open={dialog === 'history'}
        onOpenChange={(o) => !o && setDialog(null)}
        onRestore={readOnly ? undefined : (restored) => setWidgets(restored)}
      />
      <ConfirmDialog
        open={dialog === 'archive'}
        onOpenChange={(o) => !o && setDialog(null)}
        title={`Archive ${dashboard.title}?`}
        description="It moves to the archived dashboards for everyone and can't be edited until it's unarchived."
        action="Archive"
        onConfirm={() => setArchived.mutateAsync({ id: dashboard.id, archived: true })}
      />
    </CursorContext.Provider>
  )
}

// useDraft keeps edits as unsaved changes in this browser until they are
// saved, so switching vehicles or reloading never loses them. While there are
// none, it follows the dashboard's latest version. Read-only viewers see the
// saved version, and a draft from before they lost access is kept for if
// they get it back.
function useDraft(dashboard: DashboardModel, readOnly: boolean) {
  const saved = useMemo(() => widgetsOf(dashboard.doc), [dashboard.doc])
  const [state, setState] = useState(() => {
    const stored = loadDraft(dashboard.id)
    return stored ?? { base: dashboard.version, widgets: saved }
  })
  const [seen, setSeen] = useState({ version: dashboard.version, saved })
  if (seen.version !== dashboard.version) {
    setSeen({ version: dashboard.version, saved })
    if (sameWidgets(state.widgets, seen.saved)) setState({ base: dashboard.version, widgets: saved })
  }
  const dirty = useMemo(() => !sameWidgets(state.widgets, saved), [state.widgets, saved])

  useEffect(() => {
    if (!readOnly) storeDraft(dashboard.id, dirty ? state : null)
  }, [dashboard.id, dirty, state, readOnly])

  const setWidgets = useCallback(
    (update: Widget[] | ((prev: Widget[]) => Widget[])) =>
      setState((s) => ({ ...s, widgets: typeof update === 'function' ? update(s.widgets) : update })),
    [],
  )
  const editable = !readOnly && dirty
  return {
    widgets: readOnly ? saved : state.widgets,
    setWidgets,
    dirty: editable,
    base: state.base,
    behind: editable && state.base < dashboard.version,
    discard: () => setState({ base: dashboard.version, widgets: saved }),
    saved: (version: number) => setState((s) => ({ ...s, base: version })),
  }
}
