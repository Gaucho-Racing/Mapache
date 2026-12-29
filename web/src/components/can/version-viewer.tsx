import { TriangleAlert } from 'lucide-react'
import { useState } from 'react'
import { BitLayout } from '@/components/can/bit-layout'
import { FilterMenu, SearchInput } from '@/components/app/filters'
import { Panel } from '@/components/hud/panel'
import { Badge } from '@/components/ui/badge'
import { Segmented } from '@/components/ui/segmented'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatCANID, type DBCDefinition, type DBCMessage, type DBCSignal } from '@/lib/can'
import { cn } from '@/lib/utils'

export function VersionViewer({
  definition,
  message: selectedName,
  onSelectMessage,
}: {
  definition: DBCDefinition
  message: string | undefined
  onSelectMessage: (name: string) => void
}) {
  const [query, setQuery] = useState('')
  const [node, setNode] = useState<string | null>(null)
  const messages = definition.messages ?? []
  const nodes = (definition.nodes ?? []).map((n) => n.name)
  const warnings = definition.warnings ?? []

  const q = query.trim().toLowerCase()
  const visible = messages.filter((m) => {
    if (node && m.transmitter !== node && !(m.transmitters ?? []).includes(node)) return false
    if (!q) return true
    return (
      m.name.toLowerCase().includes(q) ||
      formatCANID(m).toLowerCase().includes(q) ||
      (m.signals ?? []).some((s) => s.name.toLowerCase().includes(q))
    )
  })
  const selected = messages.find((m) => m.name === selectedName) ?? visible[0] ?? messages[0]

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <SearchInput
          placeholder="Search messages, IDs and signals"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="w-full sm:w-72"
        />
        {nodes.length > 0 && <FilterMenu label="Transmitter" value={node} options={nodes} onChange={setNode} />}
      </div>

      <div className="grid items-start gap-4 2xl:grid-cols-12">
        <Panel
          title="Messages"
          meta={visible.length === messages.length ? `${messages.length}` : `${visible.length} of ${messages.length}`}
          className="2xl:col-span-5"
          bodyClassName="max-h-[40rem] overflow-y-auto px-0 pb-0"
        >
          {visible.length === 0 ? (
            <p className="px-4 pb-4 text-sm text-muted-foreground">
              {messages.length === 0 ? 'This file defines no messages.' : 'No messages match.'}
            </p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>ID</TableHead>
                  <TableHead>Message</TableHead>
                  <TableHead className="text-right">Bytes</TableHead>
                  <TableHead className="text-right">Signals</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {visible.map((m) => (
                  <TableRow
                    key={m.name}
                    data-state={m === selected ? 'selected' : undefined}
                    className="relative cursor-pointer"
                  >
                    <TableCell className="font-mono text-xs">{formatCANID(m)}</TableCell>
                    <TableCell>
                      <button
                        type="button"
                        onClick={() => onSelectMessage(m.name)}
                        className="text-left font-medium outline-none after:absolute after:inset-0 focus-visible:underline"
                      >
                        {m.name}
                      </button>
                      <div className="text-xs text-muted-foreground">{m.transmitter || 'No transmitter'}</div>
                    </TableCell>
                    <TableCell className="text-right font-mono text-xs tabular-nums">{m.size}</TableCell>
                    <TableCell className="text-right font-mono text-xs tabular-nums">
                      {m.signals?.length ?? 0}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </Panel>

        <div className="space-y-4 2xl:col-span-7">
          {selected && <MessageDetail key={selected.name} message={selected} />}
          {warnings.length > 0 && <Warnings warnings={warnings} />}
        </div>
      </div>
    </div>
  )
}

function MessageDetail({ message }: { message: DBCMessage }) {
  const signals = message.signals ?? []
  const switchSignal = signals.find((s) => s.multiplexer)
  const muxValues = [
    ...new Set(
      signals.flatMap((s) => [
        ...(s.multiplex_value !== null ? [s.multiplex_value] : []),
        ...(s.multiplex_ranges ?? []).flatMap((r) => (r.high - r.low < 16 ? range(r.low, r.high) : [r.low])),
      ]),
    ),
  ].sort((a, b) => a - b)
  const [mux, setMux] = useState(muxValues[0] ?? 0)
  const [highlighted, setHighlighted] = useState<string | null>(null)

  const active = signals.filter((s) => {
    if (!s.decodable) return false
    if (s.multiplex_value === null && !s.multiplex_ranges?.length) return true
    if (s.multiplex_value === mux) return true
    return (s.multiplex_ranges ?? []).some((r) => mux >= r.low && mux <= r.high)
  })
  const receivers = [...new Set(signals.flatMap((s) => s.receivers ?? []))]

  return (
    <Panel
      title={message.name}
      channel={`${formatCANID(message)} · ${message.size} ${message.size === 1 ? 'byte' : 'bytes'}`}
      meta={message.cycle_time_ms ? `every ${message.cycle_time_ms} ms` : undefined}
      bodyClassName="space-y-4 px-0 pb-0"
    >
      <div className="space-y-3 px-4">
        <div className="flex flex-wrap gap-1.5">
          <Badge variant="outline">{message.extended ? 'Extended ID' : 'Standard ID'}</Badge>
          {message.fd && <Badge variant="outline">CAN FD</Badge>}
          <Badge variant="outline">Sent by {message.transmitter || 'no node'}</Badge>
          {(message.transmitters ?? [])
            .filter((t) => t !== message.transmitter)
            .map((t) => (
              <Badge key={t} variant="outline">
                Also sent by {t}
              </Badge>
            ))}
          {receivers.length > 0 && <Badge variant="outline">Read by {receivers.join(', ')}</Badge>}
        </div>
        {message.comment && <p className="text-sm whitespace-pre-line text-muted-foreground">{message.comment}</p>}
        {switchSignal && muxValues.length > 0 && (
          <div className="flex flex-wrap items-center gap-2 text-sm">
            <span className="text-muted-foreground">
              Layout when <span className="font-mono text-foreground">{switchSignal.name}</span> is
            </span>
            <Segmented
              label={`${switchSignal.name} value`}
              value={String(mux)}
              options={muxValues.map((v) => ({ value: String(v), label: muxLabel(switchSignal, v) }))}
              onChange={(v) => setMux(Number(v))}
              className="h-8"
            />
          </div>
        )}
        {message.size > 0 ? (
          <BitLayout size={message.size} signals={active} highlighted={highlighted} onHighlight={setHighlighted} />
        ) : (
          <p className="text-sm text-muted-foreground">This message has no payload.</p>
        )}
      </div>

      {signals.length > 0 && (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Signal</TableHead>
              <TableHead>Bits</TableHead>
              <TableHead>Type</TableHead>
              <TableHead>Scaling</TableHead>
              <TableHead>Range</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {signals.map((s) => (
              <SignalRow
                key={s.name}
                signal={s}
                dimmed={!active.includes(s)}
                highlighted={highlighted === s.name}
                onHighlight={setHighlighted}
              />
            ))}
          </TableBody>
        </Table>
      )}
    </Panel>
  )
}

function SignalRow({
  signal: s,
  dimmed,
  highlighted,
  onHighlight,
}: {
  signal: DBCSignal
  dimmed: boolean
  highlighted: boolean
  onHighlight: (name: string | null) => void
}) {
  const values = s.value_descriptions ?? []
  return (
    <TableRow
      onMouseEnter={() => onHighlight(s.name)}
      onMouseLeave={() => onHighlight(null)}
      className={cn('align-top', highlighted && 'bg-hud/10', dimmed && 'opacity-50')}
    >
      <TableCell className="max-w-72 whitespace-normal">
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="font-mono text-xs font-medium">{s.name}</span>
          {s.multiplexer && <Badge variant="outline">Multiplexer</Badge>}
          {s.multiplex_value !== null && <Badge variant="outline">When {s.multiplex_value}</Badge>}
          {!s.decodable && <Badge variant="outline">Not decoded</Badge>}
        </div>
        {s.comment && <div className="mt-0.5 text-xs text-muted-foreground">{s.comment}</div>}
        {values.length > 0 && (
          <div className="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 font-mono text-[11px] text-muted-foreground">
            {values.slice(0, 8).map((v) => (
              <span key={v.value}>
                <span className="text-subtle-foreground">{v.value}</span> {v.description}
              </span>
            ))}
            {values.length > 8 && <span>+{values.length - 8} more</span>}
          </div>
        )}
      </TableCell>
      <TableCell className="font-mono text-xs whitespace-nowrap">
        {s.start_bit} | {s.size}
        <div className="text-muted-foreground">{s.byte_order === 'little_endian' ? 'Intel' : 'Motorola'}</div>
      </TableCell>
      <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
        {s.value_type === 'integer'
          ? s.signed
            ? 'Signed'
            : 'Unsigned'
          : s.value_type === 'float'
            ? 'Float'
            : 'Double'}
      </TableCell>
      <TableCell className="font-mono text-xs whitespace-nowrap">
        × {s.factor} {s.offset < 0 ? '−' : '+'} {Math.abs(s.offset)}
      </TableCell>
      <TableCell className="font-mono text-xs whitespace-nowrap">
        {s.min === 0 && s.max === 0 ? '—' : `${s.min} to ${s.max}`}
        {s.unit && <span className="ml-1 text-muted-foreground">{s.unit}</span>}
      </TableCell>
    </TableRow>
  )
}

function Warnings({ warnings }: { warnings: { line: number; message: string }[] }) {
  return (
    <Panel title="Warnings" meta={`${warnings.length}`} bodyClassName="px-0 pb-0">
      <p className="flex items-start gap-2 px-4 pb-3 text-xs text-muted-foreground">
        <TriangleAlert className="mt-px size-3.5 shrink-0 text-status-warning" />
        These don&apos;t stop the file from being used, but parts of it may not mean what was intended.
      </p>
      <ul className="max-h-64 divide-y overflow-y-auto border-t font-mono text-xs">
        {warnings.map((w, i) => (
          <li key={i} className="flex gap-3 px-4 py-2">
            <span className="w-16 shrink-0 text-right text-subtle-foreground tabular-nums">line {w.line}</span>
            <span>{w.message}</span>
          </li>
        ))}
      </ul>
    </Panel>
  )
}

function muxLabel(signal: DBCSignal, value: number) {
  const label = signal.value_descriptions?.find((v) => v.value === value)?.description
  return label ? `${value} · ${label}` : String(value)
}

function range(low: number, high: number) {
  return Array.from({ length: high - low + 1 }, (_, i) => low + i)
}
