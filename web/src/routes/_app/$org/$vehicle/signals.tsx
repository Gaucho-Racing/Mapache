import { createFileRoute, Link } from '@tanstack/react-router'
import { Download, SquareTerminal } from 'lucide-react'
import { useState } from 'react'
import { SearchInput } from '@/components/app/filters'
import { PageHeader } from '@/components/app/page-header'
import { LineChart } from '@/components/charts/line-chart'
import { Sparkline } from '@/components/charts/sparkline'
import { Panel } from '@/components/hud/panel'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useOrg } from '@/hooks/use-org'
import { useCurrentVehicle, useTelemetry } from '@/hooks/use-vehicle'
import { cn } from '@/lib/utils'
import { signalNodes, signals, type Signal } from '@/mocks/signals'

export const Route = createFileRoute('/_app/$org/$vehicle/signals')({
  component: Signals,
})

const NOW = 1834
const HISTORY_SECONDS = 120
const HISTORY_HZ = 2
const historyTime = Array.from(
  { length: HISTORY_SECONDS * HISTORY_HZ },
  (_, i) => NOW - HISTORY_SECONDS + (i + 1) / HISTORY_HZ,
)

function Signals() {
  const vehicle = useCurrentVehicle()
  const telemetry = useTelemetry(vehicle)
  const [node, setNode] = useState<string | null>(null)
  const [query, setQuery] = useState('')
  const [selected, setSelected] = useState<Signal>(signals.find((s) => s.name === 'bcu.cell_temp_max')!)

  const filtered = signals.filter(
    (s) => (!node || s.node === node) && `${s.name} ${s.label}`.toLowerCase().includes(query.trim().toLowerCase()),
  )

  return (
    <>
      <PageHeader title="Signals" scope="vehicle">
        {telemetry && (
          <span className="hidden font-mono text-xs text-muted-foreground md:inline">{telemetry.config}</span>
        )}
        <Button variant="outline" size="sm">
          <Download />
          Export DBC
        </Button>
      </PageHeader>

      <div className="grid gap-4 p-4 md:p-6 xl:grid-cols-12">
        <Panel
          title="Nodes"
          meta={`${signalNodes.length} nodes`}
          className="self-start xl:col-span-3"
          bodyClassName="px-2 pb-2"
        >
          <nav className="space-y-0.5">
            <NodeButton active={node === null} count={signals.length} onClick={() => setNode(null)}>
              All signals
            </NodeButton>
            {signalNodes.map((n) => (
              <NodeButton
                key={n}
                active={node === n}
                count={signals.filter((s) => s.node === n).length}
                onClick={() => setNode(n)}
              >
                {n}
              </NodeButton>
            ))}
          </nav>
        </Panel>

        <div className="min-w-0 space-y-4 xl:col-span-9">
          <SearchInput
            placeholder="Search by name or description"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="w-full sm:w-80"
          />

          <SignalDetail signal={selected} vehicle={vehicle.slug} />

          <Panel title={node ?? 'All signals'} meta={`${filtered.length} signals`} bodyClassName="px-0 pb-0">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Signal</TableHead>
                  <TableHead>Unit</TableHead>
                  <TableHead className="text-right">Rate</TableHead>
                  <TableHead>Type</TableHead>
                  <TableHead>CAN ID</TableHead>
                  <TableHead className="text-right">Last value</TableHead>
                  <TableHead className="w-28">Last 2 min</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {filtered.map((s) => (
                  <TableRow
                    key={s.name}
                    data-state={s.name === selected.name ? 'selected' : undefined}
                    onClick={() => setSelected(s)}
                    className="cursor-pointer"
                  >
                    <TableCell>
                      <div className="font-mono text-[13px]">{s.name}</div>
                      <div className="text-xs text-muted-foreground">{s.label}</div>
                    </TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">{s.unit || '—'}</TableCell>
                    <TableCell className="text-right font-mono text-xs tabular-nums">{s.rate} Hz</TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">{s.type}</TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">{s.canId}</TableCell>
                    <TableCell className="text-right font-mono font-semibold tabular-nums">
                      {s.at(NOW).toFixed(s.decimals)}
                    </TableCell>
                    <TableCell>
                      <Sparkline
                        values={historyTime.filter((_, i) => i % 4 === 0).map(s.at)}
                        domain={s.range}
                        className="h-6 w-24"
                      />
                    </TableCell>
                  </TableRow>
                ))}
                {filtered.length === 0 && (
                  <TableRow>
                    <TableCell colSpan={7} className="py-10 text-center text-muted-foreground">
                      No signals match “{query}”.
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </Panel>
        </div>
      </div>
    </>
  )
}

function SignalDetail({ signal, vehicle }: { signal: Signal; vehicle: string }) {
  const org = useOrg()
  const values = historyTime.map(signal.at)
  const meta: [string, string][] = [
    ['Node', signal.node],
    ['CAN ID', signal.canId],
    ['Bits', signal.bits],
    ['Type', signal.type],
    ['Scale', String(signal.scale)],
    ['Offset', String(signal.offset)],
    ['Range', `${signal.range[0]} – ${signal.range[1]} ${signal.unit}`],
    ['Rate', `${signal.rate} Hz`],
  ]

  return (
    <Panel
      title={signal.label}
      channel={signal.name}
      actions={
        <Button asChild variant="ghost" size="xs">
          <Link to="/$org/$vehicle/queries" params={{ org: org.slug, vehicle }}>
            <SquareTerminal />
            Query
          </Link>
        </Button>
      }
    >
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="lg:col-span-2">
          <LineChart
            x={historyTime}
            series={[{ key: signal.name, label: signal.label, color: 'var(--series-1)', values }]}
            domain={signal.range}
            unit={signal.unit}
            decimals={signal.decimals}
            height={200}
          />
        </div>
        <dl className="grid grid-cols-2 content-start gap-px overflow-hidden rounded-lg border bg-border">
          {meta.map(([label, value]) => (
            <div key={label} className="bg-panel px-3 py-2">
              <dt className="text-xs text-muted-foreground">{label}</dt>
              <dd className="font-mono text-sm">{value}</dd>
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
      <span className="flex-1 text-left">{children}</span>
      <span className="font-mono text-[11px] text-muted-foreground tabular-nums">{count}</span>
    </button>
  )
}
