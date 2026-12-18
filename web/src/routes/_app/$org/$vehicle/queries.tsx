import { createFileRoute } from '@tanstack/react-router'
import { ChartLine, LoaderCircle, Play, Plus, Save, Table2, TableProperties } from 'lucide-react'
import { useState } from 'react'
import { PageHeader } from '@/components/app/page-header'
import { LineChart } from '@/components/charts/line-chart'
import { Panel } from '@/components/hud/panel'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { cn } from '@/lib/utils'
import { savedQueries, tables, type QueryResult, type SavedQuery } from '@/mocks/queries'

export const Route = createFileRoute('/_app/$org/$vehicle/queries')({
  component: QueriesPage,
})

function QueriesPage() {
  const vehicle = useCurrentVehicle()
  return <Queries key={vehicle.id} />
}

const seriesColors = ['var(--series-1)', 'var(--series-2)', 'var(--series-3)', 'var(--series-4)']

function Queries() {
  const vehicle = useCurrentVehicle()
  const withVehicle = (query: SavedQuery) => query.sql.replace('{vehicle}', `'${vehicle.id}'`)
  const [active, setActive] = useState(savedQueries[0])
  const [sql, setSql] = useState(() => withVehicle(savedQueries[0]))
  const [result, setResult] = useState<QueryResult | null>(savedQueries[0].result)
  const [running, setRunning] = useState(false)
  const [view, setView] = useState<'chart' | 'table'>('chart')

  const open = (query: SavedQuery) => {
    setActive(query)
    setSql(withVehicle(query))
    setResult(query.result)
  }

  const run = () => {
    setRunning(true)
    setTimeout(() => {
      setResult(active.result)
      setRunning(false)
    }, 450)
  }

  return (
    <>
      <PageHeader title="Queries" scope="vehicle">
        <Button variant="outline" size="sm">
          <Plus />
          New query
        </Button>
      </PageHeader>

      <div className="grid gap-4 p-4 md:p-6 xl:grid-cols-12">
        <div className="space-y-4 xl:col-span-3">
          <Panel title="Saved" meta={String(savedQueries.length)} bodyClassName="px-2 pb-2">
            <ul className="space-y-0.5">
              {savedQueries.map((q) => (
                <li key={q.id}>
                  <button
                    type="button"
                    onClick={() => open(q)}
                    className={cn(
                      'relative w-full rounded-md px-2 py-1.5 text-left outline-none hover:bg-muted focus-visible:ring-[3px] focus-visible:ring-ring/50',
                      q.id === active.id &&
                        'bg-muted before:absolute before:inset-y-1.5 before:left-0 before:w-0.5 before:rounded-full before:bg-hud',
                    )}
                  >
                    <div className="truncate text-sm font-medium">{q.name}</div>
                    <div className="truncate text-xs text-muted-foreground">
                      {q.author} · {q.updated}
                    </div>
                  </button>
                </li>
              ))}
            </ul>
          </Panel>

          <Panel title="Tables" channel="ClickHouse" bodyClassName="px-0 pb-0">
            <ul className="divide-y border-t">
              {tables.map((t) => (
                <li key={t.name} className="space-y-1 px-4 py-2.5">
                  <div className="flex items-center gap-2">
                    <TableProperties className="size-3.5 text-muted-foreground" />
                    <span className="font-mono text-[13px]">{t.name}</span>
                    <span className="ml-auto font-mono text-[11px] text-subtle-foreground">{t.rows} rows</span>
                  </div>
                  <p className="font-mono text-[11px] leading-relaxed text-muted-foreground">{t.columns.join(', ')}</p>
                </li>
              ))}
            </ul>
          </Panel>
        </div>

        <div className="min-w-0 space-y-4 xl:col-span-9">
          <Panel
            title={active.name}
            channel="SQL"
            actions={
              <>
                <Button variant="ghost" size="xs">
                  <Save />
                  Save
                </Button>
                <Button size="xs" onClick={run} disabled={running}>
                  {running ? <LoaderCircle className="animate-spin" /> : <Play />}
                  Run
                  <kbd className="ml-1 font-mono text-[10px] opacity-60">⌘↵</kbd>
                </Button>
              </>
            }
            bodyClassName="px-0 pb-0"
          >
            <SqlEditor value={sql} onChange={setSql} onRun={run} />
          </Panel>

          <Panel
            title="Results"
            meta={
              result &&
              `${result.rows.length} rows · ${result.scannedRows.toLocaleString()} scanned · ${result.elapsedMs} ms`
            }
            actions={<ViewToggle view={view} onChange={setView} />}
            className={cn(running && 'opacity-60 transition-opacity')}
          >
            {result && view === 'chart' && <ResultChart result={result} />}
            {result && view === 'table' && <ResultTable result={result} />}
          </Panel>
        </div>
      </div>
    </>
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
        rows={lines}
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

function ResultChart({ result }: { result: QueryResult }) {
  const valueColumns = result.columns.filter((c) => c.key !== result.x)
  return (
    <LineChart
      x={result.rows.map((r) => r[result.x])}
      series={valueColumns.map((c, i) => ({
        key: c.key,
        label: c.label,
        color: seriesColors[i],
        values: result.rows.map((r) => r[c.key]),
      }))}
      domain={result.domain}
      unit={result.unit}
      decimals={valueColumns[0].decimals}
      height={260}
      formatX={(v) => `Lap ${v}`}
    />
  )
}

function ResultTable({ result }: { result: QueryResult }) {
  return (
    <div className="-mx-4 -mb-4 max-h-80 overflow-y-auto">
      <Table className="font-mono tabular-nums">
        <TableHeader className="sticky top-0 bg-panel">
          <TableRow>
            {result.columns.map((c) => (
              <TableHead key={c.key} className="text-right first:text-left">
                {c.key}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {result.rows.map((row, i) => (
            <TableRow key={i}>
              {result.columns.map((c) => (
                <TableCell key={c.key} className="py-1.5 text-right first:text-left">
                  {row[c.key].toFixed(c.decimals)}
                  {c.unit && <span className="ml-1 text-[10px] text-muted-foreground">{c.unit}</span>}
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}
