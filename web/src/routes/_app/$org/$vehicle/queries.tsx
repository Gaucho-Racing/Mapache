import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import {
  ChartLine,
  ChevronDown,
  CircleCheck,
  Code,
  Eye,
  EyeOff,
  LoaderCircle,
  Play,
  Plus,
  Radio,
  Sigma,
  Table2,
  TableProperties,
  TriangleAlert,
  X,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { SearchInput } from '@/components/app/filters'
import { PageHeader } from '@/components/app/page-header'
import { LineChart, type LineSeries } from '@/components/charts/line-chart'
import { tickFormat, timeTicks } from '@/components/charts/scale'
import { LiveDot } from '@/components/dashboard/status'
import { Panel } from '@/components/hud/panel'
import { ExpressionInput } from '@/components/query/expression-input'
import { QueryBuilder, type DeviceOption } from '@/components/query/query-builder'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Segmented } from '@/components/ui/segmented'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useLiveQuery, type LiveStatus } from '@/hooks/use-live-query'
import { useOrg } from '@/hooks/use-org'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { request } from '@/lib/api'
import { formatCompact } from '@/lib/format'
import {
  catalogQuery,
  metricsQuery,
  problemOf,
  toNumbers,
  vehicleQueryPath,
  type Catalog,
  type MetricQuery,
  type QueryProblem,
  type QueryStats,
  type SQLResult,
} from '@/lib/query'
import { devicesQuery } from '@/lib/core'
import { emptyBuilt, fromExpr, toExpr, type Built } from '@/lib/query-builder'
import { vehicleSignalsQuery } from '@/lib/signals'
import { cn } from '@/lib/utils'

const modes = ['metrics', 'sql'] as const
type Mode = (typeof modes)[number]

const ranges = {
  '1m': 60_000,
  '5m': 300_000,
  '15m': 900_000,
  '1h': 3_600_000,
  '6h': 21_600_000,
  '24h': 86_400_000,
  '7d': 604_800_000,
}
type Range = keyof typeof ranges
const maxLiveMs = ranges['6h']

const intervals = ['auto', '10ms', '100ms', '250ms', '1s', '5s', '10s', '1m', '5m'] as const
type Interval = (typeof intervals)[number]

const resolutions = ['10ms', '100ms', '1s', '10s', '1m'] as const

type Search = {
  mode: Mode
  range: Range
  live: boolean
  interval: Interval
  queries: MetricQuery[]
  sql: string
  resolution: string
}

const defaults: Search = {
  mode: 'metrics',
  range: '15m',
  live: false,
  interval: 'auto',
  queries: [],
  sql: '',
  resolution: '100ms',
}

type Draft = MetricQuery & { built?: Built | null }

const defaultSQL = `SELECT ts, *
FROM signals
ORDER BY ts DESC
LIMIT 100`

function isQueryList(v: unknown): v is MetricQuery[] {
  return (
    Array.isArray(v) &&
    v.every((q) => q && typeof q === 'object' && typeof q.name === 'string' && typeof q.expr === 'string')
  )
}

export const Route = createFileRoute('/_app/$org/$vehicle/queries')({
  validateSearch: (s: Record<string, unknown>): Partial<Search> => ({
    mode: modes.includes(s.mode as Mode) ? (s.mode as Mode) : undefined,
    range: typeof s.range === 'string' && s.range in ranges ? (s.range as Range) : undefined,
    live: s.live === true || s.live === 'true' ? true : undefined,
    interval: intervals.includes(s.interval as Interval) ? (s.interval as Interval) : undefined,
    queries: isQueryList(s.queries) ? s.queries : undefined,
    sql: typeof s.sql === 'string' ? s.sql : undefined,
    resolution: typeof s.resolution === 'string' ? s.resolution : undefined,
  }),
  component: QueriesPage,
})

function QueriesPage() {
  const vehicle = useCurrentVehicle()
  return <Queries key={vehicle.id} />
}

const seriesColors = ['var(--series-1)', 'var(--series-2)', 'var(--series-3)', 'var(--series-4)']
const letters = 'abcdefghijklmnopqrstuvwxyz'

function nextName(queries: MetricQuery[]) {
  const used = new Set(queries.map((q) => q.name))
  for (const l of letters) if (!used.has(l)) return l
  return `q${queries.length + 1}`
}

function Queries() {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const raw = Route.useSearch()
  const search: Search = {
    ...defaults,
    sql: defaultSQL,
    ...Object.fromEntries(Object.entries(raw).filter(([, v]) => v !== undefined)),
  }
  const navigate = Route.useNavigate()
  const signals = useQuery(vehicleSignalsQuery(org.id, vehicle.id))
  const catalog = useQuery(catalogQuery)
  const signalNames = useMemo(() => (signals.data ?? []).map((s) => s.name).sort(), [signals.data])

  const devices = useQuery(devicesQuery(org.id))
  const deviceOptions = useMemo(() => (devices.data ?? []).map((d) => ({ id: d.id, name: d.name })), [devices.data])
  const [drafts, setDrafts] = useState<Draft[]>(() =>
    search.queries.length ? search.queries : [{ name: 'a', expr: '', built: emptyBuilt() }],
  )
  const [autoRun, setAutoRun] = useState(0)
  const [sqlDraft, setSqlDraft] = useState(search.sql)
  const [runAt, setRunAt] = useState(() => Date.now())
  const focused = useRef(0)

  const liveAllowed = ranges[search.range] <= maxLiveMs
  const live = search.live && liveAllowed
  const setSearch = (patch: Partial<Search>) =>
    void navigate({ search: (prev) => ({ ...prev, ...patch }), replace: true, resetScroll: false })

  const run = () => {
    setRunAt(Date.now())
    if (search.mode === 'metrics') {
      setSearch({
        queries: drafts
          .filter((q) => q.expr.trim())
          .map(({ name, expr, hidden }) => (hidden ? { name, expr, hidden } : { name, expr })),
      })
    } else setSearch({ sql: sqlDraft })
  }

  const catalogData = catalog.data
  const resolve = (q: Draft): Draft =>
    q.built === undefined && catalogData
      ? { ...q, built: fromExpr(q.expr, catalogData.aggs, catalogData.functions) }
      : q
  const rows = useMemo(
    () =>
      catalogData
        ? drafts.map((q) =>
            q.built === undefined ? { ...q, built: fromExpr(q.expr, catalogData.aggs, catalogData.functions) } : q,
          )
        : drafts,
    [drafts, catalogData],
  )

  const runRef = useRef(run)
  useEffect(() => {
    runRef.current = run
  })
  useEffect(() => {
    if (autoRun === 0) return
    const t = setTimeout(() => runRef.current(), 400)
    return () => clearTimeout(t)
  }, [autoRun])

  const insertSignal = (name: string) => {
    if (search.mode === 'sql') {
      setSqlDraft((s) => `${s.trimEnd()} \`${name}\``)
      return
    }
    setDrafts((qs) => {
      const i = Math.min(focused.current, qs.length - 1)
      const q = resolve(qs[i])
      if (q.built && q.built.signal) {
        const built = emptyBuilt(name)
        return [...qs, { name: nextName(qs), expr: toExpr(built), built }]
      }
      if (q.built) {
        const built = { ...q.built, signal: name }
        return qs.map((x, j) => (j === i ? { ...x, built, expr: toExpr(built) } : x))
      }
      return qs.map((x, j) => (j === i ? { ...x, expr: x.expr.trim() ? `${x.expr} ${name}` : `avg:${name}` } : x))
    })
    setAutoRun((n) => n + 1)
  }

  return (
    <>
      <PageHeader title="Queries" scope="vehicle" />

      <div className="flex flex-wrap items-center gap-2 px-4 pt-4 md:px-6 md:pt-6">
        <Segmented
          label="Query language"
          value={search.mode}
          onChange={(mode) => setSearch({ mode })}
          options={[
            { value: 'metrics', label: 'Metrics' },
            { value: 'sql', label: 'SQL' },
          ]}
        />
        <Segmented
          label="Time range"
          value={search.range}
          onChange={(range) => {
            setRunAt(Date.now())
            setSearch({ range })
          }}
          options={(Object.keys(ranges) as Range[]).map((r) => ({ value: r, label: r }))}
        />
        <Button
          variant="outline"
          size="sm"
          aria-pressed={live}
          disabled={!liveAllowed}
          title={liveAllowed ? undefined : 'Live queries cover at most the last 6 hours'}
          onClick={() => setSearch({ live: !search.live })}
          className={cn(live && 'border-hud text-hud')}
        >
          {live ? <LiveDot className="size-1.5" /> : <Radio />}
          Live
        </Button>
        {search.mode === 'metrics' ? (
          <Choice
            label="Interval"
            value={search.interval}
            options={intervals}
            onChange={(interval) => setSearch({ interval })}
          />
        ) : (
          <Choice
            label="Resolution"
            value={search.resolution}
            options={resolutions}
            onChange={(resolution) => setSearch({ resolution })}
          />
        )}
        <Button size="sm" className="ml-auto" onClick={run}>
          <Play />
          Run
          <kbd className="ml-1 font-mono text-[10px] opacity-60">⌘↵</kbd>
        </Button>
      </div>

      <div className="grid gap-4 p-4 md:p-6 xl:grid-cols-12">
        <div className="space-y-4 xl:col-span-3">
          <SignalList names={signalNames} loading={signals.isPending} onPick={insertSignal} />
          <Reference mode={search.mode} catalog={catalog.data} />
        </div>

        <div className="min-w-0 space-y-4 xl:col-span-9">
          {search.mode === 'metrics' ? (
            <Metrics
              orgId={org.id}
              vehicleId={vehicle.id}
              search={search}
              live={live}
              runAt={runAt}
              drafts={rows}
              setDrafts={(f) => setDrafts((qs) => f(qs.map(resolve)))}
              devices={deviceOptions}
              onBuilderChange={() => setAutoRun((n) => n + 1)}
              onFocusQuery={(i) => (focused.current = i)}
              onRun={run}
              signalNames={signalNames}
            />
          ) : (
            <Sql
              orgId={org.id}
              vehicleId={vehicle.id}
              search={search}
              live={live}
              runAt={runAt}
              draft={sqlDraft}
              setDraft={setSqlDraft}
              onRun={run}
            />
          )}
        </div>
      </div>
    </>
  )
}

function Choice<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: T
  options: readonly T[]
  onChange: (v: T) => void
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm">
          <span className="text-muted-foreground">{label}</span>
          <span className="font-mono">{value}</span>
          <ChevronDown className="text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-36">
        {options.map((o) => (
          <DropdownMenuItem key={o} onSelect={() => onChange(o)} className="font-mono">
            <span className="flex-1">{o}</span>
            {o === value && <CircleCheck className="text-hud" />}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function SignalList({ names, loading, onPick }: { names: string[]; loading: boolean; onPick: (name: string) => void }) {
  const [filter, setFilter] = useState('')
  const needle = filter.trim().toLowerCase()
  const shown = needle ? names.filter((n) => n.includes(needle)) : names
  return (
    <Panel title="Signals" meta={loading ? undefined : String(names.length)} bodyClassName="px-0 pb-0">
      <div className="px-3 pb-2">
        <SearchInput placeholder="Filter signals" value={filter} onChange={(e) => setFilter(e.target.value)} />
      </div>
      <ul className="max-h-80 overflow-y-auto border-t py-1">
        {shown.map((n) => (
          <li key={n}>
            <button
              type="button"
              onClick={() => onPick(n)}
              title="Add to the query"
              className="w-full truncate px-4 py-1 text-left font-mono text-[12px] outline-none hover:bg-muted focus-visible:bg-muted"
            >
              {n}
            </button>
          </li>
        ))}
        {!loading && shown.length === 0 && (
          <li className="px-4 py-3 text-xs text-muted-foreground">
            {names.length ? 'No signals match.' : 'No signals collected yet.'}
          </li>
        )}
      </ul>
    </Panel>
  )
}

function Reference({ mode, catalog }: { mode: Mode; catalog: Catalog | undefined }) {
  const [filter, setFilter] = useState('')
  if (!catalog) return null
  if (mode === 'sql') {
    return (
      <Panel title="Tables" bodyClassName="px-0 pb-0">
        <ul className="divide-y border-t">
          {catalog.tables.map((t) => (
            <li key={t.name} className="space-y-1 px-4 py-2.5">
              <div className="flex items-center gap-2">
                <TableProperties className="size-3.5 text-muted-foreground" />
                <span className="font-mono text-[13px]">{t.name}</span>
              </div>
              <p className="text-xs leading-relaxed text-muted-foreground">{t.doc}</p>
            </li>
          ))}
        </ul>
      </Panel>
    )
  }
  const needle = filter.trim().toLowerCase()
  const fns = catalog.functions.filter(
    (f) => !needle || f.signature.includes(needle) || f.doc.toLowerCase().includes(needle),
  )
  return (
    <Panel title="Functions" meta={String(catalog.functions.length)} bodyClassName="px-0 pb-0">
      <div className="space-y-1.5 px-4 pb-2 text-xs text-muted-foreground">
        <p className="font-mono text-[11px] leading-relaxed break-all">
          agg:signal{'{'}device:id,!upload:id{'}'}.rollup(agg, 1s).fill(zero)
        </p>
        <p>
          Aggregations: <span className="font-mono">{catalog.aggs.join(', ')}</span>. Refer to another query with{' '}
          <span className="font-mono">$a</span>.
        </p>
      </div>
      <div className="px-3 pb-2">
        <SearchInput placeholder="Filter functions" value={filter} onChange={(e) => setFilter(e.target.value)} />
      </div>
      <ul className="max-h-96 divide-y overflow-y-auto border-t">
        {fns.map((f) => (
          <li key={f.signature} className="space-y-0.5 px-4 py-2">
            <div className="font-mono text-[12px]">{f.signature}</div>
            <p className="text-xs text-muted-foreground">{f.doc}</p>
          </li>
        ))}
      </ul>
    </Panel>
  )
}

type Plot = { x: number[]; series: { name: string; label: string; values: number[] }[]; stepMs: number }

function Metrics({
  orgId,
  vehicleId,
  search,
  live,
  runAt,
  drafts,
  setDrafts,
  devices,
  onBuilderChange,
  onFocusQuery,
  onRun,
  signalNames,
}: {
  orgId: string
  vehicleId: string
  search: Search
  live: boolean
  runAt: number
  drafts: Draft[]
  setDrafts: (f: (qs: Draft[]) => Draft[]) => void
  devices: DeviceOption[]
  onBuilderChange: () => void
  onFocusQuery: (i: number) => void
  onRun: () => void
  signalNames: string[]
}) {
  const catalog = useQuery(catalogQuery)
  const [view, setView] = useState<'chart' | 'table'>('chart')
  const [showSql, setShowSql] = useState(false)
  const committed = search.queries
  const interval = search.interval === 'auto' ? undefined : search.interval
  const spanMs = ranges[search.range]

  const history = useQuery({
    ...metricsQuery(orgId, vehicleId, {
      queries: committed,
      from: new Date(runAt - spanMs).toISOString(),
      to: new Date(runAt).toISOString(),
      interval,
    }),
    enabled: !live && committed.length > 0,
    placeholderData: keepPreviousData,
  })
  const stream = useLiveQuery(
    orgId,
    vehicleId,
    live && committed.length > 0 ? { queries: committed, window: search.range, interval } : null,
  )

  const problem: QueryProblem | null = live ? stream.problem : problemOf(history.error)
  const plot: Plot | null = useMemo(() => {
    if (live) {
      const f = stream.frame
      if (!f || f.series.length === 0) return null
      const n = f.series[0].values.length
      return {
        x: Array.from({ length: n }, (_, i) => f.startMs + i * f.stepMs),
        series: f.series.map((s) => ({ name: s.name, label: labelOf(s.name, s.expr), values: s.values })),
        stepMs: f.stepMs,
      }
    }
    const d = history.data
    if (!d || d.series.length === 0) return null
    const n = d.series[0].values.length
    return {
      x: Array.from({ length: n }, (_, i) => d.start_ms + i * d.step_ms),
      series: d.series.map((s) => ({ name: s.name, label: labelOf(s.name, s.expr), values: toNumbers(s.values) })),
      stepMs: d.step_ms,
    }
  }, [live, stream.frame, history.data])

  const stats: QueryStats | null = live ? (stream.frame?.stats ?? null) : (history.data?.stats ?? null)
  const warnings = live ? (stream.frame?.warnings ?? []) : (history.data?.warnings ?? [])
  const queryNames = drafts.map((q) => q.name)
  const update = (i: number, patch: Partial<Draft>) =>
    setDrafts((qs) => qs.map((q, j) => (j === i ? { ...q, ...patch } : q)))
  const toBuilder = (q: Draft) => (catalog.data ? fromExpr(q.expr, catalog.data.aggs, catalog.data.functions) : null)

  return (
    <>
      <Panel title="Queries" channel="Metrics" bodyClassName="space-y-2">
        {drafts.map((q, i) => (
          <div key={q.name} className="flex items-start gap-2" onFocus={() => onFocusQuery(i)}>
            <span
              className={cn(
                'flex h-8 w-8 shrink-0 items-center justify-center rounded-md border font-mono text-xs',
                q.hidden ? 'text-subtle-foreground' : 'text-foreground',
              )}
            >
              {q.name}
            </span>
            <div className="min-w-0 flex-1">
              {q.built && catalog.data ? (
                <QueryBuilder
                  value={q.built}
                  onChange={(built) => {
                    update(i, { built, expr: toExpr(built) })
                    onBuilderChange()
                  }}
                  catalog={catalog.data}
                  signals={signalNames}
                  devices={devices}
                />
              ) : (
                <ExpressionInput
                  label={`Query ${q.name}`}
                  value={q.expr}
                  onChange={(expr) => update(i, { expr })}
                  onSubmit={onRun}
                  signals={signalNames}
                  functions={catalog.data?.functions ?? []}
                  aggs={catalog.data?.aggs ?? []}
                  queryNames={queryNames.filter((n) => n !== q.name)}
                  problem={problem?.query === q.name ? problem : null}
                  placeholder={q.built === null && !q.expr ? '$a * $b / 1000' : 'avg:inverter.motor_temp'}
                />
              )}
              {q.built && problem?.query === q.name && (
                <p className="mt-1 text-xs text-destructive">{problem.message}</p>
              )}
            </div>
            <Button
              variant="ghost"
              size="icon"
              className="size-8"
              aria-pressed={!q.built}
              aria-label={q.built ? `Edit ${q.name} as text` : `Edit ${q.name} in the builder`}
              title={
                q.built || toBuilder(q)
                  ? q.built
                    ? 'Edit as text'
                    : 'Edit in the builder'
                  : 'This expression uses more than the builder can show'
              }
              disabled={!q.built && !toBuilder(q)}
              onClick={() => update(i, { built: q.built ? null : toBuilder(q) })}
            >
              <Code />
            </Button>
            <Button
              variant="ghost"
              size="icon"
              className="size-8"
              aria-label={q.hidden ? `Show ${q.name}` : `Hide ${q.name}`}
              title={q.hidden ? 'Hidden from results; other queries can still use it' : 'Hide from results'}
              onClick={() => update(i, { hidden: !q.hidden })}
            >
              {q.hidden ? <EyeOff /> : <Eye />}
            </Button>
            <Button
              variant="ghost"
              size="icon"
              className="size-8"
              aria-label={`Remove ${q.name}`}
              disabled={drafts.length === 1}
              onClick={() => setDrafts((qs) => qs.filter((_, j) => j !== i))}
            >
              <X />
            </Button>
          </div>
        ))}
        <div className="flex items-center gap-2 pt-1">
          <Button
            variant="outline"
            size="xs"
            disabled={drafts.length >= 26}
            onClick={() => setDrafts((qs) => [...qs, { name: nextName(qs), expr: '', built: emptyBuilt() }])}
          >
            <Plus />
            Add query
          </Button>
          <Button
            variant="outline"
            size="xs"
            disabled={drafts.length >= 26 || drafts.length === 0}
            onClick={() =>
              setDrafts((qs) => [
                ...qs,
                {
                  name: nextName(qs),
                  expr: qs
                    .map((q) => `$${q.name}`)
                    .slice(0, 2)
                    .join(' + '),
                  built: null,
                },
              ])
            }
          >
            <Sigma />
            Add formula
          </Button>
        </div>
        {problem && !problem.query && <p className="text-sm text-destructive">{problem.message}</p>}
      </Panel>

      <Panel
        title="Results"
        meta={stats && <StatsLine stats={stats} />}
        actions={
          <>
            {live && <LiveBadge status={stream.status} lagMs={stream.frame?.lag?.device_ms} />}
            {!live && stats && stats.statements.length > 0 && (
              <Button variant="ghost" size="xs" aria-pressed={showSql} onClick={() => setShowSql((s) => !s)}>
                <Code />
                SQL
              </Button>
            )}
            <ViewToggle view={view} onChange={setView} />
          </>
        }
        className={cn(history.isFetching && !live && 'opacity-70 transition-opacity')}
      >
        {warnings.length > 0 && (
          <ul className="mb-3 space-y-1">
            {warnings.map((w) => (
              <li key={w} className="flex items-center gap-1.5 text-xs text-muted-foreground">
                <TriangleAlert className="size-3.5 text-status-warning" aria-label="Warning" />
                {w}
              </li>
            ))}
          </ul>
        )}
        {showSql && stats && !live && (
          <pre className="mb-3 max-h-60 overflow-auto rounded-md border bg-panel-raised p-3 font-mono text-[11px] leading-relaxed whitespace-pre-wrap">
            {stats.statements.join('\n\n')}
          </pre>
        )}
        {committed.length === 0 ? (
          <Empty>Write a query and press Run.</Empty>
        ) : !plot ? (
          <Empty>
            {(live ? stream.status !== 'failed' && !problem : history.isPending) ? (
              <LoaderCircle className="size-4 animate-spin" />
            ) : (
              'Nothing to show.'
            )}
          </Empty>
        ) : view === 'chart' ? (
          <Charts plot={plot} />
        ) : (
          <SummaryTable plot={plot} />
        )}
      </Panel>
    </>
  )
}

function labelOf(name: string, expr: string) {
  return expr.length > 48 ? `${name} · ${expr.slice(0, 47)}…` : `${name} · ${expr}`
}

function StatsLine({ stats }: { stats: QueryStats }) {
  return (
    <>
      {stats.buckets.toLocaleString()} points · {formatStep(stats.step_ms)} step
      {stats.rows_read > 0 && ` · ${formatCompact(stats.rows_read)} read`} · {Math.round(stats.elapsed_ms)} ms
    </>
  )
}

const liveStates: Record<LiveStatus, { label: string; icon: ReactNode }> = {
  connecting: { label: 'Connecting', icon: <LoaderCircle className="size-3.5 animate-spin text-muted-foreground" /> },
  live: { label: 'Live', icon: <LiveDot className="size-1.5" /> },
  reconnecting: { label: 'Reconnecting', icon: <TriangleAlert className="size-3.5 text-status-warning" /> },
  failed: { label: 'Stopped', icon: <TriangleAlert className="size-3.5 text-status-critical" /> },
}

function LiveBadge({ status, lagMs }: { status: LiveStatus; lagMs?: number }) {
  const s = liveStates[status]
  return (
    <span className="flex items-center gap-1.5 text-xs font-medium" title="Time from the device's clock to this page">
      {s.icon}
      {s.label}
      {status === 'live' && lagMs !== undefined && (
        <span className="font-mono text-[11px] font-normal text-muted-foreground tabular-nums">
          {Math.max(0, Math.round(lagMs))} ms behind
        </span>
      )}
    </span>
  )
}

function Charts({ plot }: { plot: Plot }) {
  const [hover, setHover] = useState<number | null>(null)
  const groups: Plot['series'][] = []
  for (let i = 0; i < plot.series.length; i += 4) groups.push(plot.series.slice(i, i + 4))
  const from = plot.x[0]
  const to = plot.x[plot.x.length - 1]
  return (
    <div className="space-y-4">
      {groups.map((group, gi) => {
        const lines: LineSeries[] = group.map((s, i) => ({
          key: s.name,
          label: s.label,
          color: seriesColors[i],
          values: s.values,
        }))
        const domain = domainOf(group.flatMap((s) => s.values))
        if (!domain || plot.x.length < 2) {
          return <Empty key={gi}>No readings in this range for {group.map((s) => s.name).join(', ')}.</Empty>
        }
        return (
          <LineChart
            key={gi}
            x={plot.x}
            series={lines}
            domain={domain}
            unit=""
            height={groups.length > 1 ? 200 : 280}
            formatX={tickFormat(from, to)}
            formatY={formatAxis}
            formatValue={formatNumber}
            ticks={timeTicks}
            hover={hover}
            onHover={setHover}
          />
        )
      })}
    </div>
  )
}

function SummaryTable({ plot }: { plot: Plot }) {
  return (
    <div className="-mx-4 -mb-4 overflow-x-auto">
      <Table className="font-mono tabular-nums">
        <TableHeader>
          <TableRow>
            <TableHead>Query</TableHead>
            {['Last', 'Min', 'Max', 'Avg', 'Points'].map((h) => (
              <TableHead key={h} className="text-right">
                {h}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {plot.series.map((s) => {
            const finite = s.values.filter(Number.isFinite)
            const last = [...s.values].reverse().find(Number.isFinite)
            const cells = finite.length
              ? [
                  last ?? NaN,
                  Math.min(...finite),
                  Math.max(...finite),
                  finite.reduce((a, b) => a + b, 0) / finite.length,
                ]
              : [NaN, NaN, NaN, NaN]
            return (
              <TableRow key={s.name}>
                <TableCell className="max-w-80 truncate py-1.5">{s.label}</TableCell>
                {cells.map((v, i) => (
                  <TableCell key={i} className="py-1.5 text-right">
                    {formatNumber(v)}
                  </TableCell>
                ))}
                <TableCell className="py-1.5 text-right">{finite.length.toLocaleString()}</TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
    </div>
  )
}

function Sql({
  orgId,
  vehicleId,
  search,
  live,
  runAt,
  draft,
  setDraft,
  onRun,
}: {
  orgId: string
  vehicleId: string
  search: Search
  live: boolean
  runAt: number
  draft: string
  setDraft: (s: string) => void
  onRun: () => void
}) {
  const spanMs = ranges[search.range]
  const [view, setView] = useState<'chart' | 'table'>('table')
  const result = useQuery({
    queryKey: ['query', orgId, vehicleId, 'sql', search.sql, search.resolution, spanMs, live ? 'live' : runAt],
    queryFn: () => {
      const to = live ? Date.now() : runAt
      return request<SQLResult>('POST', `${vehicleQueryPath(orgId, vehicleId)}/sql`, {
        sql: search.sql,
        resolution: search.resolution,
        from: new Date(to - spanMs).toISOString(),
        to: new Date(to).toISOString(),
      })
    },
    refetchInterval: live ? 2000 : false,
    retry: false,
    staleTime: live ? 0 : 30_000,
    placeholderData: keepPreviousData,
  })
  const problem = problemOf(result.error)
  const chart = result.data ? chartOf(result.data) : null

  return (
    <>
      <Panel
        title="Query"
        channel="SQL"
        bodyClassName="px-0 pb-0"
        actions={
          <Button size="xs" variant="ghost" onClick={onRun} disabled={result.isFetching && !live}>
            {result.isFetching && !live ? <LoaderCircle className="animate-spin" /> : <Play />}
            Run
          </Button>
        }
      >
        <SqlEditor value={draft} onChange={setDraft} onRun={onRun} />
      </Panel>

      <Panel
        title="Results"
        meta={
          result.data && (
            <>
              {result.data.rows.length.toLocaleString()}
              {result.data.truncated && '+'} rows
              {result.data.stats.rows_read > 0 && ` · ${formatCompact(result.data.stats.rows_read)} read`} ·{' '}
              {Math.round(result.data.stats.elapsed_ms)} ms
            </>
          )
        }
        actions={
          <>
            {live && (
              <span className="flex items-center gap-1.5 text-xs font-medium">
                <LiveDot className="size-1.5" />
                Every 2s
              </span>
            )}
            {chart && <ViewToggle view={view} onChange={setView} />}
          </>
        }
        className={cn(result.isFetching && !live && 'opacity-70 transition-opacity')}
      >
        {problem && (
          <p className="mb-3 overflow-x-auto font-mono text-xs whitespace-pre text-destructive">{problem.message}</p>
        )}
        {result.data?.truncated && (
          <p className="mb-3 flex items-center gap-1.5 text-xs text-muted-foreground">
            <TriangleAlert className="size-3.5 text-status-warning" aria-label="Warning" />
            Showing the first {result.data.rows.length.toLocaleString()} rows. Add a LIMIT or aggregate to see the rest.
          </p>
        )}
        {!result.data ? (
          <Empty>
            {result.isPending && !problem ? <LoaderCircle className="size-4 animate-spin" /> : 'Nothing to show.'}
          </Empty>
        ) : view === 'chart' && chart ? (
          <SqlChart chart={chart} />
        ) : (
          <SqlTable result={result.data} />
        )}
      </Panel>
    </>
  )
}

type SqlChartData = { x: number[]; series: { name: string; values: number[] }[]; omitted: number }

function chartOf(result: SQLResult): SqlChartData | null {
  const t = result.columns.findIndex((c) => c.kind === 'time')
  const numeric = result.columns.map((c, i) => [c, i] as const).filter(([c]) => c.kind === 'number')
  if (t < 0 || numeric.length === 0 || result.rows.length < 2) return null
  const rows = [...result.rows]
    .filter((r) => typeof r[t] === 'number')
    .sort((a, b) => (a[t] as number) - (b[t] as number))
  return {
    x: rows.map((r) => r[t] as number),
    series: numeric.slice(0, 4).map(([c, i]) => ({
      name: c.name,
      values: rows.map((r) => (typeof r[i] === 'number' ? (r[i] as number) : NaN)),
    })),
    omitted: Math.max(0, numeric.length - 4),
  }
}

function SqlChart({ chart }: { chart: SqlChartData }) {
  const domain = domainOf(chart.series.flatMap((s) => s.values))
  if (!domain) return <Empty>No numbers to chart.</Empty>
  const from = chart.x[0]
  const to = chart.x[chart.x.length - 1]
  return (
    <>
      <LineChart
        x={chart.x}
        series={chart.series.map((s, i) => ({ key: s.name, label: s.name, color: seriesColors[i], values: s.values }))}
        domain={domain}
        unit=""
        height={280}
        formatX={tickFormat(from, to)}
        formatY={formatAxis}
        formatValue={formatNumber}
        ticks={timeTicks}
      />
      {chart.omitted > 0 && (
        <p className="mt-2 text-xs text-muted-foreground">
          Charting the first 4 number columns; {chart.omitted} more are in the table.
        </p>
      )}
    </>
  )
}

const timeFormat = new Intl.DateTimeFormat(undefined, {
  month: 'short',
  day: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  fractionalSecondDigits: 3,
})

function SqlTable({ result }: { result: SQLResult }) {
  const cell = (v: unknown, kind: string) => {
    if (v === null || v === undefined) return <span className="text-subtle-foreground">null</span>
    if (kind === 'time' && typeof v === 'number') return timeFormat.format(new Date(v))
    if (kind === 'number' && typeof v === 'number') return formatNumber(v)
    return typeof v === 'string' ? v : JSON.stringify(v)
  }
  return (
    <div className="-mx-4 -mb-4 max-h-[32rem] overflow-auto">
      <Table className="font-mono text-[12px] tabular-nums">
        <TableHeader className="sticky top-0 bg-panel">
          <TableRow>
            {result.columns.map((c) => (
              <TableHead key={c.name} title={c.type} className={cn(c.kind === 'number' && 'text-right')}>
                {c.name}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {result.rows.map((row, i) => (
            <TableRow key={i}>
              {result.columns.map((c, j) => (
                <TableCell key={c.name} className={cn('py-1 whitespace-nowrap', c.kind === 'number' && 'text-right')}>
                  {cell(row[j], c.kind)}
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

function SqlEditor({ value, onChange, onRun }: { value: string; onChange: (v: string) => void; onRun: () => void }) {
  const lines = value.split('\n').length
  return (
    <div className="flex border-t bg-panel-raised font-mono text-[13px] leading-6">
      <div aria-hidden className="border-r px-3 py-3 text-right text-subtle-foreground select-none">
        {Array.from({ length: lines }, (_, i) => (
          <div key={i}>{i + 1}</div>
        ))}
      </div>
      <textarea
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
            e.preventDefault()
            onRun()
          }
        }}
        spellCheck={false}
        aria-label="SQL query"
        rows={Math.max(4, lines)}
        className="flex-1 resize-none overflow-hidden bg-transparent px-3 py-3 outline-none"
      />
    </div>
  )
}

function ViewToggle({ view, onChange }: { view: 'chart' | 'table'; onChange: (v: 'chart' | 'table') => void }) {
  return (
    <div className="flex rounded-md border p-0.5">
      {(
        [
          ['chart', ChartLine, 'Chart'],
          ['table', Table2, 'Table'],
        ] as const
      ).map(([key, Icon, label]) => (
        <button
          key={key}
          type="button"
          onClick={() => onChange(key)}
          aria-pressed={view === key}
          className={cn(
            'flex h-6 items-center gap-1 rounded-sm px-2 text-xs text-muted-foreground outline-none hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50',
            view === key && 'bg-muted font-medium text-foreground',
          )}
        >
          <Icon className="size-3.5" />
          {label}
        </button>
      ))}
    </div>
  )
}

function Empty({ children }: { children: ReactNode }) {
  return <div className="flex h-40 items-center justify-center text-sm text-muted-foreground">{children}</div>
}

function domainOf(values: number[]): [number, number] | null {
  let min = Infinity
  let max = -Infinity
  for (const v of values) {
    if (!Number.isFinite(v)) continue
    if (v < min) min = v
    if (v > max) max = v
  }
  if (min === Infinity) return null
  const span = max - min
  const pad = span > Math.abs(max) * 1e-9 ? span * 0.05 : Math.max(1, Math.abs(max) * 0.05)
  return [min - pad, max + pad]
}

function formatNumber(v: number) {
  if (!Number.isFinite(v)) return '–'
  const a = Math.abs(v)
  if (a >= 1e9 || (a > 0 && a < 1e-3)) return v.toExponential(3)
  return v.toLocaleString(undefined, { maximumFractionDigits: a >= 100 ? 1 : 3 })
}

function formatAxis(v: number) {
  const a = Math.abs(v)
  if (a >= 1e6 || (a > 0 && a < 1e-3)) return v.toExponential(1)
  return v.toLocaleString(undefined, { maximumFractionDigits: 2 })
}

function formatStep(ms: number) {
  if (ms < 1000) return `${+ms.toFixed(3)}ms`
  if (ms < 60_000) return `${+(ms / 1000).toFixed(3)}s`
  if (ms < 3_600_000) return `${+(ms / 60_000).toFixed(2)}m`
  return `${+(ms / 3_600_000).toFixed(2)}h`
}
