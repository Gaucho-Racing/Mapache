import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Check, ChevronDown } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { toast } from 'sonner'
import { PageHeader } from '@/components/app/page-header'
import { formatClock } from '@/components/charts/scale'
import { SESSION_ELAPSED_SECONDS, live } from '@/components/dashboard/mock-data'
import { Panel } from '@/components/hud/panel'
import { TimingValue } from '@/components/hud/timing'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { DOC_SCHEMA, parseDocument, type DashboardDocument } from '@/dashboard/doc'
import { DashboardGrid, DashboardRuntime } from '@/dashboard/host'
import { mockSession, mockSource } from '@/dashboard/mock-source'
import { ViewStore } from '@/dashboard/store'
import { extent, initialState } from '@/dashboard/view'
import { defaultDocument, registry } from '@/dashboard/widgets/registry'
import { useOrg } from '@/hooks/use-org'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { errorMessage } from '@/lib/api'
import { dashboardQuery, dashboardsQuery, useCreateDashboard, type Dashboard, type DashboardWithDoc } from '@/lib/core'

const BUILT_IN = 'built-in'

export const Route = createFileRoute('/_app/$org/$vehicle/dashboard')({
  validateSearch: (search: Record<string, unknown>): { dashboard?: string } => ({
    dashboard: typeof search.dashboard === 'string' ? search.dashboard : undefined,
  }),
  component: DashboardPage,
})

const ranges = [
  { label: 'Last 2 minutes', seconds: 120 },
  { label: 'Last 10 minutes', seconds: 600 },
  { label: 'Whole session', seconds: SESSION_ELAPSED_SECONDS },
]

function createStore(seconds: number) {
  const store = new ViewStore(initialState([mockSession], Date.now() * 1000))
  showLast(store, seconds)
  return store
}

function showLast(store: ViewStore, seconds: number) {
  const [, end] = extent(store.getState(), Date.now() * 1000)
  store.dispatch({ type: 'setView', view: [end - seconds * 1_000_000, end] })
}

type Loaded = { document: DashboardDocument } | { error: string } | { loading: true }

function load(chosen: string | undefined, saved: DashboardWithDoc | undefined, error: Error | null): Loaded {
  if (chosen === BUILT_IN) return { document: defaultDocument }
  if (error) return { error: errorMessage(error) }
  if (!saved) return { loading: true }
  try {
    return { document: parseDocument(saved.doc, saved.doc_schema) }
  } catch (e) {
    return { error: e instanceof Error ? e.message : String(e) }
  }
}

function DashboardPage() {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const search = Route.useSearch()
  const navigate = useNavigate()
  const [range, setRange] = useState(ranges[0])
  const [store] = useState(() => createStore(ranges[0].seconds))
  useEffect(() => () => store.dispose(), [store])

  const list = useQuery(dashboardsQuery(org.id))
  const dashboards = (list.data ?? []).filter((d) => !d.archived_at)
  const chosen =
    search.dashboard ??
    (list.isPending ? undefined : (dashboards.find((d) => d.scope === 'personal')?.id ?? dashboards[0]?.id ?? BUILT_IN))
  const saved = useQuery({
    ...dashboardQuery(org.id, chosen ?? ''),
    enabled: chosen !== undefined && chosen !== BUILT_IN,
  })

  const loaded = load(chosen, saved.data, saved.error)

  const create = useCreateDashboard(org.id)
  const saveBuiltIn = () =>
    create.mutate(
      { title: 'Vehicle dashboard', doc: defaultDocument, doc_schema: DOC_SCHEMA },
      {
        onSuccess: (d) => navigate({ to: '.', search: { dashboard: d.id } }),
        onError: (error) => toast.error('Could not save the dashboard', { description: errorMessage(error) }),
      },
    )

  const title = chosen === BUILT_IN ? 'Built-in' : (dashboards.find((d) => d.id === chosen)?.title ?? saved.data?.title)

  return (
    <>
      <TimingStrip />

      <div className="space-y-4 p-4 md:p-6">
        <div className="flex flex-wrap items-center gap-2">
          <DashboardPicker dashboards={dashboards} chosen={chosen} title={title} />
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="sm">
                {range.label}
                <ChevronDown className="text-muted-foreground" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-44">
              {ranges.map((r) => (
                <DropdownMenuItem
                  key={r.label}
                  onSelect={() => {
                    setRange(r)
                    showLast(store, r.seconds)
                  }}
                >
                  <span className="flex-1">{r.label}</span>
                  {r === range && <Check className="stroke-3" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
          <Button variant="outline" size="sm">
            {live.session}
            <ChevronDown className="text-muted-foreground" />
          </Button>
          {chosen === BUILT_IN && (
            <Button size="sm" className="ml-auto" disabled={create.isPending} onClick={saveBuiltIn}>
              Save as my dashboard
            </Button>
          )}
        </div>

        {'document' in loaded ? (
          <DashboardRuntime store={store} source={mockSource}>
            <DashboardGrid document={loaded.document} registry={registry} vehicleID={vehicle.id} />
          </DashboardRuntime>
        ) : 'error' in loaded ? (
          <Panel title="This dashboard cannot be opened">
            <p className="text-sm text-muted-foreground">{loaded.error}</p>
          </Panel>
        ) : null}
      </div>
    </>
  )
}

function DashboardPicker({
  dashboards,
  chosen,
  title,
}: {
  dashboards: Dashboard[]
  chosen: string | undefined
  title: string | undefined
}) {
  const yours = dashboards.filter((d) => d.scope === 'personal')
  const templates = dashboards.filter((d) => d.scope === 'template')
  const item = (id: string, label: string) => (
    <DropdownMenuItem key={id} asChild>
      <Link to="." search={{ dashboard: id }}>
        <span className="flex-1 truncate">{label}</span>
        {id === chosen && <Check className="stroke-3" />}
      </Link>
    </DropdownMenuItem>
  )
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm" className="max-w-64">
          <span className="truncate">{title ?? 'Dashboard'}</span>
          <ChevronDown className="text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-60">
        {yours.length > 0 && (
          <>
            <DropdownMenuLabel>Yours</DropdownMenuLabel>
            {yours.map((d) => item(d.id, d.title))}
            <DropdownMenuSeparator />
          </>
        )}
        {templates.length > 0 && (
          <>
            <DropdownMenuLabel>Templates</DropdownMenuLabel>
            {templates.map((d) => item(d.id, d.title))}
            <DropdownMenuSeparator />
          </>
        )}
        {item(BUILT_IN, 'Built-in')}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function TimingStrip() {
  return (
    <PageHeader title="Dashboard" scope="vehicle">
      <div className="hidden items-stretch divide-x rounded-lg border bg-panel lg:flex">
        <StripCell label="Lap">{live.lap}</StripCell>
        <StripCell label="Last">{live.lastLap}</StripCell>
        <StripCell label="Best">
          <TimingValue value={live.bestLap} timing="best" />
        </StripCell>
        <StripCell label="Delta">
          <span className={live.delta < 0 ? 'text-timing-personal' : 'text-timing-slower'}>
            {live.delta < 0 ? '−' : '+'}
            {Math.abs(live.delta).toFixed(2)}
          </span>
        </StripCell>
        <StripCell label="Elapsed">{formatClock(SESSION_ELAPSED_SECONDS)}</StripCell>
      </div>
    </PageHeader>
  )
}

function StripCell({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-baseline gap-1.5 px-3 py-1.5">
      <span className="text-[11px] text-muted-foreground">{label}</span>
      <span className="font-mono text-sm font-semibold tabular-nums">{children}</span>
    </div>
  )
}
