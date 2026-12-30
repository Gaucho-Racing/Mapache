import { Check, Copy, TriangleAlert } from 'lucide-react'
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
      const set = sources.get(r.signal.mapache_signal) ?? new Set()
      set.add(r.message.name)
      sources.set(r.signal.mapache_signal, set)
    }
    return new Set([...sources].filter(([, set]) => set.size > 1).map(([name]) => name))
  }, [rows])

  const showGraph = conflictsOnly && conflicts.size > 0
  const q = query.trim().toLowerCase()
  const visible = rows.filter((r) => {
    if (showGraph && !conflicts.has(r.signal.mapache_signal)) return false
    if (node && r.message.transmitter !== node) return false
    if (!q) return true
    return (
      r.signal.mapache_signal.includes(q) ||
      r.signal.name.toLowerCase().includes(q) ||
      r.message.name.toLowerCase().includes(q) ||
      formatCANID(r.message).toLowerCase().includes(q)
    )
  })
  const stored = new Set(rows.map((r) => r.signal.mapache_signal)).size

  return (
    <Panel
      title="Signals"
      meta={
        showGraph
          ? `${conflicts.size} conflicts`
          : visible.length === rows.length
            ? `${stored} names`
            : `${visible.length} of ${rows.length}`
      }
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
              {showGraph ? 'Show all signals' : 'Review conflicts'}
            </button>
          </p>
        )}
      </div>
      {showGraph ? (
        <ConflictGraph rows={visible} onSelectMessage={onSelectMessage} />
      ) : visible.length === 0 ? (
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
                  conflict={conflicts.has(r.signal.mapache_signal)}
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
            {s.mapache_signal}
          </button>
          {named(s) && <Badge variant="outline">Named in file</Badge>}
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

const signalAttribute = 'MapacheSignal'
const rowHeight = 56
const linkWidth = 96

function named(s: DBCSignal) {
  return (s.attributes ?? []).some((a) => a.name === signalAttribute)
}

function ConflictGraph({ rows, onSelectMessage }: { rows: Row[]; onSelectMessage: (name: string) => void }) {
  const groups = new Map<string, Row[]>()
  for (const r of rows) groups.set(r.signal.mapache_signal, [...(groups.get(r.signal.mapache_signal) ?? []), r])

  if (groups.size === 0) return <p className="border-t px-4 py-4 text-sm text-muted-foreground">No conflicts match.</p>
  return (
    <div className="border-t">
      <div className="space-y-1.5 border-b px-4 py-3 text-xs text-muted-foreground">
        <p>
          Give each signal its own name with a <span className="font-mono text-foreground">{signalAttribute}</span>{' '}
          attribute, or rename it. Copy a line below, edit the name, and add it to the file along with:
        </p>
        <pre className="w-fit rounded-md bg-panel-raised px-2 py-1 font-mono text-foreground">
          BA_DEF_ SG_ &quot;{signalAttribute}&quot; STRING;
        </pre>
      </div>
      <ul className="divide-y">
        {[...groups].map(([name, sources]) => (
          <li key={name} className="overflow-x-auto px-4 py-3">
            <ConflictGroup name={name} sources={sources} onSelectMessage={onSelectMessage} />
          </li>
        ))}
      </ul>
    </div>
  )
}

function ConflictGroup({
  name,
  sources,
  onSelectMessage,
}: {
  name: string
  sources: Row[]
  onSelectMessage: (name: string) => void
}) {
  const height = sources.length * rowHeight
  const mid = height / 2
  return (
    <div className="flex min-w-fit items-stretch">
      <ol className="w-[26rem] shrink-0">
        {sources.map((r) => (
          <li key={r.message.name} style={{ height: rowHeight }} className="flex items-center py-1">
            <SourceCard row={r} onSelect={() => onSelectMessage(r.message.name)} />
          </li>
        ))}
      </ol>
      <svg width={linkWidth} height={height} className="shrink-0 text-status-warning" aria-hidden>
        {sources.map((r, i) => {
          const y = i * rowHeight + rowHeight / 2
          return (
            <path
              key={r.message.name}
              d={`M0 ${y} C${linkWidth / 2} ${y} ${linkWidth / 2} ${mid} ${linkWidth - 6} ${mid}`}
              fill="none"
              stroke="currentColor"
              strokeWidth={1.5}
            />
          )
        })}
        <circle cx={linkWidth - 4} cy={mid} r={3.5} fill="currentColor" />
      </svg>
      <div className="flex shrink-0 items-center">
        <div className="rounded-lg border border-status-warning/50 bg-status-warning/10 px-3 py-2">
          <div className="font-mono text-xs font-medium">{name}</div>
          <div className="text-xs text-muted-foreground">
            written by {sources.length} {sources.length === 1 ? 'signal' : 'signals'}
          </div>
        </div>
      </div>
    </div>
  )
}

function SourceCard({ row: r, onSelect }: { row: Row; onSelect: () => void }) {
  const s = r.signal
  const receivers = s.receivers?.filter((n) => n !== 'Vector__XXX') ?? []
  const rawID = r.message.extended ? (r.message.id | 0x80000000) >>> 0 : r.message.id
  return (
    <div className="flex h-full w-full items-center gap-2 rounded-lg border bg-panel-raised px-3">
      <button
        type="button"
        onClick={onSelect}
        className="min-w-0 flex-1 text-left outline-none focus-visible:underline"
      >
        <div className="truncate font-mono text-xs">
          <span className="font-medium">{s.name}</span> <span className="text-muted-foreground">in</span>{' '}
          {r.message.name}
        </div>
        <div className="truncate text-xs text-muted-foreground">
          <span className="font-mono">{formatCANID(r.message)}</span>
          {receivers.length > 0 && ` · to ${receivers.join(', ')}`}
          {s.unit && ` · ${s.unit}`}
          {r.conditions.length > 0 && ` · when ${r.conditions.join(', ')}`}
        </div>
      </button>
      <CopyButton text={`BA_ "${signalAttribute}" SG_ ${rawID} ${s.name} "${s.mapache_signal}";`} />
    </div>
  )
}

function CopyButton({ text }: { text: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <button
      type="button"
      title="Copy a MapacheSignal line for this signal"
      aria-label={`Copy a ${signalAttribute} line`}
      onClick={() =>
        void navigator.clipboard.writeText(text).then(() => {
          setCopied(true)
          setTimeout(() => setCopied(false), 1500)
        })
      }
      className="shrink-0 rounded-md p-1.5 text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50"
    >
      {copied ? <Check className="size-3.5 text-status-good" /> : <Copy className="size-3.5" />}
    </button>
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
      a.signal.mapache_signal.localeCompare(b.signal.mapache_signal) || a.message.name.localeCompare(b.message.name),
  )
}
