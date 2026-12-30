import { TriangleAlert } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Panel } from '@/components/hud/panel'
import { Badge } from '@/components/ui/badge'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatCANID, formatMuxValue, muxLayout, type DBCMessage, type DBCSignal } from '@/lib/can'
import { cn } from '@/lib/utils'

type Row = { signal: DBCSignal; message: DBCMessage; conditions: string[] }

export function SignalExplorer({
  messages,
  query,
  node,
  onSelectMessage,
}: {
  messages: DBCMessage[]
  query: string
  node: string | null
  onSelectMessage: (name: string) => void
}) {
  const [conflictsOnly, setConflictsOnly] = useState(false)
  const rows = useMemo(() => signalRows(messages), [messages])
  const conflicts = useMemo(() => {
    const sources = new Map<string, Set<string>>()
    for (const r of rows) {
      const set = sources.get(r.signal.mapache_name) ?? new Set()
      set.add(r.message.name)
      sources.set(r.signal.mapache_name, set)
    }
    return new Set([...sources].filter(([, set]) => set.size > 1).map(([name]) => name))
  }, [rows])

  const q = query.trim().toLowerCase()
  const visible = rows.filter((r) => {
    if (conflictsOnly && !conflicts.has(r.signal.mapache_name)) return false
    if (node && r.message.transmitter !== node) return false
    if (!q) return true
    return (
      r.signal.mapache_name.includes(q) ||
      r.signal.name.toLowerCase().includes(q) ||
      r.message.name.toLowerCase().includes(q) ||
      formatCANID(r.message).toLowerCase().includes(q)
    )
  })
  const stored = new Set(rows.map((r) => r.signal.mapache_name)).size

  return (
    <Panel
      title="Signals"
      meta={visible.length === rows.length ? `${stored} names` : `${visible.length} of ${rows.length}`}
      bodyClassName="px-0 pb-0"
    >
      <div className="space-y-2 px-4 pb-3 text-xs text-muted-foreground">
        <p>
          Each signal is recorded as <span className="font-mono text-foreground">node.signal</span>, named after the
          node that sends its message.
        </p>
        {conflicts.size > 0 && (
          <p className="flex flex-wrap items-center gap-x-1.5">
            <TriangleAlert className="size-3.5 shrink-0 text-status-warning" />
            {conflicts.size} {conflicts.size === 1 ? 'name is' : 'names are'} sent by more than one message, so their
            readings would overwrite each other.
            <button type="button" onClick={() => setConflictsOnly((v) => !v)} className="text-hud hover:underline">
              {conflictsOnly ? 'Show all signals' : 'Show only these'}
            </button>
          </p>
        )}
      </div>
      {visible.length === 0 ? (
        <p className="border-t px-4 py-4 text-sm text-muted-foreground">
          {rows.length === 0 ? 'This file defines no signals.' : 'No signals match.'}
        </p>
      ) : (
        <div className="max-h-[48rem] overflow-y-auto border-t">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Signal</TableHead>
                <TableHead>Unit</TableHead>
                <TableHead>Range</TableHead>
                <TableHead>Resolution</TableHead>
                <TableHead>Values</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {visible.map((r) => (
                <SignalRow
                  key={`${r.message.name}\u0000${r.signal.name}`}
                  row={r}
                  conflict={conflicts.has(r.signal.mapache_name)}
                  onSelect={() => onSelectMessage(r.message.name)}
                />
              ))}
            </TableBody>
          </Table>
        </div>
      )}
    </Panel>
  )
}

function SignalRow({ row: r, conflict, onSelect }: { row: Row; conflict: boolean; onSelect: () => void }) {
  const s = r.signal
  const labels = s.value_descriptions ?? []
  return (
    <TableRow className={cn('relative cursor-pointer align-top', !s.decodable && 'opacity-60')}>
      <TableCell className="max-w-96 whitespace-normal">
        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={onSelect}
            className="text-left font-mono text-xs font-medium outline-none after:absolute after:inset-0 focus-visible:underline"
          >
            {s.mapache_name}
          </button>
          {conflict && (
            <Badge className="bg-status-warning/12 text-foreground">
              <TriangleAlert className="text-status-warning" />
              Conflict
            </Badge>
          )}
          {!s.decodable && <Badge variant="outline">Not decoded</Badge>}
        </div>
        <div className="mt-0.5 text-xs text-muted-foreground">
          {s.name} in {r.message.name} <span className="font-mono">{formatCANID(r.message)}</span>
          {r.conditions.length > 0 && <span className="font-mono"> · when {r.conditions.join(', ')}</span>}
        </div>
      </TableCell>
      <TableCell className="text-xs whitespace-nowrap">{s.unit || <Empty />}</TableCell>
      <TableCell className="font-mono text-xs whitespace-nowrap tabular-nums">
        {s.min === 0 && s.max === 0 ? <Empty /> : `${s.min} to ${s.max}`}
      </TableCell>
      <TableCell className="font-mono text-xs whitespace-nowrap tabular-nums">
        {s.value_type === 'integer' ? s.factor : s.value_type === 'float' ? 'float' : 'double'}
      </TableCell>
      <TableCell className="max-w-64 text-xs whitespace-normal text-muted-foreground">
        {labels.length === 0 ? (
          s.size === 1 && s.factor === 1 && s.offset === 0 ? (
            '0 or 1'
          ) : (
            <Empty />
          )
        ) : (
          <span className="font-mono">
            {labels
              .slice(0, 3)
              .map((v) => `${v.value} ${v.description}`)
              .join(', ')}
            {labels.length > 3 && ` +${labels.length - 3}`}
          </span>
        )}
      </TableCell>
    </TableRow>
  )
}

function Empty() {
  return <span className="text-subtle-foreground">—</span>
}

function signalRows(messages: DBCMessage[]): Row[] {
  const rows: Row[] = []
  for (const message of messages) {
    const signals = message.signals ?? []
    const layout = muxLayout(signals)
    const switches = new Map(layout.switches.map((sw) => [sw.signal.name, sw]))
    for (const signal of signals) {
      const conditions = (layout.conditions.get(signal.name) ?? []).map((c) => {
        const sw = switches.get(c.switch)
        const values = c.ranges.map((r) =>
          r.low === r.high ? formatMuxValue(sw, r.low) : `${formatMuxValue(sw, r.low)}–${formatMuxValue(sw, r.high)}`,
        )
        return `${c.switch} = ${values.join(', ')}`
      })
      rows.push({ signal, message, conditions })
    }
  }
  return rows.sort(
    (a, b) =>
      a.signal.mapache_name.localeCompare(b.signal.mapache_name) || a.message.name.localeCompare(b.message.name),
  )
}
