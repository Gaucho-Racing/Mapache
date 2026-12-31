import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { Activity, SquareTerminal } from 'lucide-react'
import { useState } from 'react'
import { FormError } from '@/components/app/form'
import { SearchInput } from '@/components/app/filters'
import { PageHeader } from '@/components/app/page-header'
import { LineChart } from '@/components/charts/line-chart'
import { tickFormat, timeTicks } from '@/components/charts/scale'
import { Panel } from '@/components/hud/panel'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useCANSources, type CANSource } from '@/hooks/use-can-sources'
import { useOrg } from '@/hooks/use-org'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { formatAgo, formatCount } from '@/lib/format'
import { seriesQuery, vehicleSignalsQuery, type SignalInfo } from '@/lib/signals'
import { cn } from '@/lib/utils'

type Search = { signal?: string }

export const Route = createFileRoute('/_app/$org/$vehicle/signals')({
  validateSearch: (search: Record<string, unknown>): Search => ({
    signal: typeof search.signal === 'string' ? search.signal : undefined,
  }),
  component: Signals,
})

const chartBuckets = 300
const maxChartSpanMs = 10 * 60_000
const minChartSpanMs = 10_000

function Signals() {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const navigate = Route.useNavigate()
  const search = Route.useSearch()
  const signals = useQuery(vehicleSignalsQuery(org.id, vehicle.id))
  const list = signals.data ?? []
  const sourceOf = useCANSources(org.id, vehicle.id, list)
  const [node, setNode] = useState<string | null>(null)
  const [query, setQuery] = useState('')

  const nodes = [...new Set(list.map(nodeOf))].sort()
  const needle = query.trim().toLowerCase()
  const filtered = list.filter((s) => {
    if (node && nodeOf(s) !== node) return false
    if (!needle) return true
    const source = sourceOf(s)
    return `${s.name} ${source?.signal.comment ?? ''} ${source?.message.name ?? ''}`.toLowerCase().includes(needle)
  })
  const selected = list.find((s) => s.name === search.signal) ?? filtered[0] ?? list[0]
  const select = (name: string) =>
    void navigate({ search: (prev) => ({ ...prev, signal: name }), replace: true, resetScroll: false })

  return (
    <>
      <PageHeader title="Signals" scope="vehicle" />

      {signals.data && list.length === 0 ? (
        <div className="flex flex-col items-center gap-3 px-4 py-24 text-center">
          <span className="flex size-10 items-center justify-center rounded-lg border bg-panel text-muted-foreground">
            <Activity className="size-4" />
          </span>
          <h2 className="font-medium">No signals yet</h2>
          <p className="max-w-sm text-sm text-muted-foreground">Connect a device to start collecting telemetry.</p>
          <Button asChild size="sm" variant="outline">
            <Link to="/$org/devices" params={{ org: org.slug }}>
              Devices
            </Link>
          </Button>
        </div>
      ) : (
        <div className="grid gap-4 p-4 md:p-6 xl:grid-cols-12">
          <Panel
            title="Nodes"
            meta={`${nodes.length} ${nodes.length === 1 ? 'node' : 'nodes'}`}
            className="self-start xl:col-span-3"
            bodyClassName="px-2 pb-2"
          >
            <nav className="space-y-0.5">
              <NodeButton active={node === null} count={list.length} onClick={() => setNode(null)}>
                All signals
              </NodeButton>
              {nodes.map((n) => (
                <NodeButton
                  key={n}
                  active={node === n}
                  count={list.filter((s) => nodeOf(s) === n).length}
                  onClick={() => setNode(n)}
                >
                  {n}
                </NodeButton>
              ))}
            </nav>
          </Panel>

          <div className="min-w-0 space-y-4 xl:col-span-9">
            <SearchInput
              placeholder="Search by name, description, or message"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              className="w-full sm:w-80"
            />
            <FormError error={signals.error} />

            {selected && <SignalDetail key={selected.name} signal={selected} source={sourceOf(selected)} />}

            <Panel
              title={node ?? 'All signals'}
              meta={`${filtered.length} ${filtered.length === 1 ? 'signal' : 'signals'}`}
              bodyClassName="px-0 pb-0"
            >
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Signal</TableHead>
                    <TableHead className="text-right">Rate</TableHead>
                    <TableHead>Source</TableHead>
                    <TableHead className="text-right">Last value</TableHead>
                    <TableHead className="text-right">Last seen</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {filtered.map((s) => {
                    const source = sourceOf(s)
                    return (
                      <TableRow
                        key={s.name}
                        data-state={s.name === selected?.name ? 'selected' : undefined}
                        onClick={() => select(s.name)}
                        className="cursor-pointer"
                      >
                        <TableCell>
                          <div className="font-mono text-[13px]">{s.name}</div>
                          {source && (
                            <div className="max-w-xs truncate text-xs text-muted-foreground lg:max-w-sm">
                              {source.signal.comment || `${source.message.name}.${source.signal.name}`}
                            </div>
                          )}
                        </TableCell>
                        <TableCell className="text-right font-mono text-xs tabular-nums">{formatRate(s)}</TableCell>
                        <TableCell className="font-mono text-xs text-muted-foreground">
                          {source ? canID(source) : 'Signal'}
                        </TableCell>
                        <TableCell className="text-right font-mono font-semibold tabular-nums">
                          {formatValue(s.last_value, source)}
                          {source?.signal.unit && (
                            <span className="ml-1 text-xs font-normal text-muted-foreground">{source.signal.unit}</span>
                          )}
                        </TableCell>
                        <TableCell className="text-right text-xs text-muted-foreground">
                          {formatAgo(s.last_at)}
                        </TableCell>
                      </TableRow>
                    )
                  })}
                  {signals.data && filtered.length === 0 && (
                    <TableRow>
                      <TableCell colSpan={5} className="py-10 text-center text-muted-foreground">
                        No signals match{needle ? ` “${query.trim()}”` : ' this node'}.
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            </Panel>
          </div>
        </div>
      )}
    </>
  )
}

function SignalDetail({ signal, source }: { signal: SignalInfo; source: CANSource | undefined }) {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const last = Date.parse(signal.last_at)
  const span = Math.min(maxChartSpanMs, Math.max(minChartSpanMs, last - Date.parse(signal.first_at)))
  const bucketMs = Math.max(1, Math.ceil(span / chartBuckets))
  const to = Math.floor(last / bucketMs) * bucketMs + bucketMs
  const from = to - Math.ceil(span / bucketMs) * bucketMs
  const series = useQuery(
    seriesQuery(org.id, vehicle.id, {
      names: [signal.name],
      from: new Date(from).toISOString(),
      to: new Date(to).toISOString(),
      bucket: `${bucketMs}ms`,
    }),
  )
  const points = series.data?.series[0]?.points ?? []
  const values = points.map((p) => p[1])
  const unit = source?.signal.unit ?? ''

  const meta: [string, React.ReactNode, wide?: boolean][] = source
    ? [
        [
          'CAN Database',
          <Link
            key="database"
            to="/$org/can-databases/$database"
            params={{ org: org.slug, database: source.databaseID }}
            search={{ version: source.versionID, message: String(source.message.id) }}
            className="text-hud hover:underline"
          >
            {source.databaseName} v{source.versionNumber}
          </Link>,
          true,
        ],
        ['Message', `${source.message.name} · ${canID(source)}`, true],
        ['Bus', source.buses.join(', ')],
        [
          'Bits',
          `${source.signal.start_bit}|${source.signal.size} ${source.signal.byte_order === 'big_endian' ? 'big' : 'little'} endian`,
        ],
        ['Type', valueType(source)],
        ['Scale', `×${source.signal.factor} + ${source.signal.offset}`],
        ['Range', `${source.signal.min} – ${source.signal.max}${unit ? ` ${unit}` : ''}`],
        ['Rate', formatRate(signal)],
      ]
    : [
        ['Source', 'Sent as a signal', true],
        ['Rate', formatRate(signal)],
      ]
  meta.push(['Readings', formatCount(signal.readings)], ['Last seen', formatAgo(signal.last_at)])
  const narrowCount = meta.filter(([, , wide]) => !wide).length

  return (
    <Panel
      title={signal.name}
      channel={source && source.signal.name !== signal.name ? source.signal.name : undefined}
      actions={
        <Button asChild variant="ghost" size="xs">
          <Link
            to="/$org/$vehicle/queries"
            params={{ org: org.slug, vehicle: vehicle.slug }}
            search={{ queries: [{ name: 'a', expr: `avg:${signal.name}` }] }}
          >
            <SquareTerminal />
            Query
          </Link>
        </Button>
      }
    >
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="min-w-0 lg:col-span-2">
          {source?.signal.comment && (
            <p className="mb-3 line-clamp-2 text-sm text-muted-foreground">{source.signal.comment}</p>
          )}
          {points.length > 1 ? (
            <LineChart
              x={points.map((p) => p[0])}
              series={[{ key: signal.name, label: signal.name, color: 'var(--series-1)', values }]}
              domain={domainOf(values)}
              unit={unit}
              formatY={formatAxis}
              formatValue={(v) => formatValue(v, source)}
              height={200}
              formatX={tickFormat(from, to)}
              ticks={timeTicks}
            />
          ) : (
            <div className="flex h-[200px] items-center justify-center text-sm text-muted-foreground">
              {series.isPending ? 'Loading readings…' : 'Not enough readings to chart.'}
            </div>
          )}
          <FormError error={series.error} />
        </div>
        <dl className="grid grid-cols-2 gap-px self-start overflow-hidden rounded-lg border bg-border">
          {meta.map(([label, value, wide], i) => (
            <div
              key={label}
              className={cn(
                'min-w-0 bg-panel px-3 py-2',
                (wide || (i === meta.length - 1 && narrowCount % 2 === 1)) && 'col-span-2',
              )}
            >
              <dt className="text-xs text-muted-foreground">{label}</dt>
              <dd className="font-mono text-sm break-words">{value}</dd>
            </div>
          ))}
        </dl>
      </div>
    </Panel>
  )
}

function NodeButton({
  active,
  count,
  onClick,
  children,
}: {
  active: boolean
  count: number
  onClick: () => void
  children: string
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        'relative flex h-8 w-full items-center rounded-md px-2 text-sm outline-none hover:bg-muted focus-visible:ring-[3px] focus-visible:ring-ring/50',
        active &&
          'bg-muted font-medium before:absolute before:inset-y-1.5 before:left-0 before:w-0.5 before:rounded-full before:bg-hud',
      )}
    >
      <span className="flex-1 truncate text-left font-mono text-[13px]">{children}</span>
      <span className="font-mono text-[11px] text-muted-foreground tabular-nums">{count}</span>
    </button>
  )
}

function nodeOf(s: SignalInfo) {
  return s.name.split('.')[0]
}

function canID(source: CANSource) {
  const id = source.message.id.toString(16).toUpperCase()
  return `0x${id.padStart(source.message.extended ? 8 : 3, '0')}`
}

function valueType(source: CANSource) {
  const { signal } = source
  if (signal.value_type !== 'integer') return `${signal.value_type} (${signal.size} bit)`
  return `${signal.signed ? 'signed' : 'unsigned'} ${signal.size} bit`
}

function decimalsOf(source: CANSource | undefined) {
  const factor = Math.abs(source?.signal.factor ?? 0)
  if (!factor || factor >= 1) return source ? 0 : 3
  return Math.min(6, Math.ceil(-Math.log10(factor)))
}

function formatValue(value: number, source: CANSource | undefined) {
  const raw = source ? Math.round((value - source.signal.offset) / (source.signal.factor || 1)) : value
  const label = source?.signal.value_descriptions?.find((d) => d.value === raw)?.description
  const text =
    Math.abs(value) >= 1e9
      ? value.toExponential(3)
      : source
        ? value.toFixed(decimalsOf(source))
        : value.toLocaleString(undefined, { maximumFractionDigits: 3 })
  return label ? `${text} · ${label}` : text
}

function formatRate(s: SignalInfo) {
  const seconds = (Date.parse(s.last_at) - Date.parse(s.first_at)) / 1000
  if (s.readings < 2 || seconds <= 0) return '—'
  const hz = (s.readings - 1) / seconds
  if (hz < 0.1) return `${(hz * 60).toFixed(hz * 60 >= 1 ? 1 : 2)}/min`
  return `${hz >= 10 ? Math.round(hz) : hz.toFixed(hz >= 1 ? 1 : 2)} Hz`
}

function formatAxis(v: number) {
  if (Math.abs(v) >= 1e6) return v.toExponential(1)
  return v.toLocaleString(undefined, { maximumFractionDigits: 3 })
}

function domainOf(values: number[]): [number, number] {
  const min = Math.min(...values)
  const max = Math.max(...values)
  const span = max - min
  const pad = span > Math.abs(max) * 1e-9 ? span * 0.05 : Math.max(1, Math.abs(max) * 0.05)
  return [min - pad, max + pad]
}
