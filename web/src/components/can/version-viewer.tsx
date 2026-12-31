import { ChevronDown, ChevronLeft, ChevronRight, TriangleAlert } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { BitLayout } from '@/components/can/bit-layout'
import { SignalExplorer } from '@/components/can/signal-explorer'
import { FilterMenu, SearchInput } from '@/components/app/filters'
import { Panel } from '@/components/hud/panel'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Segmented } from '@/components/ui/segmented'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import {
  conditionsHold,
  formatCANID,
  formatMuxValue,
  muxLayout,
  type DBCDefinition,
  type DBCMessage,
  type DBCSignal,
  type MuxRange,
  type MuxSwitch,
} from '@/lib/can'
import { cn } from '@/lib/utils'

export type VersionView = 'messages' | 'signals'

export function VersionViewer({
  definition,
  view,
  message: selectedName,
  onSelectView,
  onSelectMessage,
}: {
  definition: DBCDefinition
  view: VersionView
  message: string | undefined
  onSelectView: (view: VersionView) => void
  onSelectMessage: (name: string) => void
}) {
  const [query, setQuery] = useState('')
  const [node, setNode] = useState<string | null>(null)
  const [reveal, setReveal] = useState(0)
  const rootRef = useRef<HTMLDivElement>(null)
  const listRef = useRef<HTMLDivElement>(null)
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

  const revealMessage = (name: string) => {
    if (!visible.some((m) => m.name === name)) {
      setQuery('')
      setNode(null)
    }
    onSelectMessage(name)
    setReveal((n) => n + 1)
  }

  useEffect(() => {
    if (reveal === 0 || view !== 'messages') return
    const list = listRef.current?.parentElement
    const row = listRef.current?.querySelector<HTMLElement>('tr[data-state="selected"]')
    if (list && row) {
      const offset = row.getBoundingClientRect().top - list.getBoundingClientRect().top
      list.scrollTop += offset - list.clientHeight / 2 + row.offsetHeight / 2
    }
    const top = rootRef.current?.getBoundingClientRect().top ?? 0
    if (top < 0) window.scrollBy({ top: top - 72 })
  }, [reveal, view, selected?.name])

  return (
    <div ref={rootRef} className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Segmented
          label="View"
          value={view}
          options={[
            { value: 'messages', label: 'Messages' },
            { value: 'signals', label: 'Signals' },
          ]}
          onChange={onSelectView}
          className="h-8"
        />
        <SearchInput
          placeholder={view === 'signals' ? 'Search signals and messages' : 'Search messages, IDs, and signals'}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="w-full sm:w-72"
        />
        {nodes.length > 0 && <FilterMenu label="Transmitter" value={node} options={nodes} onChange={setNode} />}
      </div>

      {view === 'signals' ? (
        <SignalExplorer messages={messages} query={query} node={node} onSelectMessage={revealMessage} />
      ) : (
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
              <div ref={listRef}>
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
              </div>
            )}
          </Panel>

          <div className="space-y-4 2xl:col-span-7">
            {selected && <MessageDetail key={selected.name} message={selected} />}
            {warnings.length > 0 && <Warnings warnings={warnings} />}
          </div>
        </div>
      )}
    </div>
  )
}

function MessageDetail({ message }: { message: DBCMessage }) {
  const signals = message.signals ?? []
  const layout = useMemo(() => muxLayout(message.signals ?? []), [message.signals])
  const [picked, setPicked] = useState<Record<string, number>>({})
  const [showAll, setShowAll] = useState(false)
  const [highlighted, setHighlighted] = useState<string | null>(null)

  const { shown, chosen, present } = layout.resolve(picked)
  const inLayout = (s: DBCSignal) => conditionsHold(layout.conditions.get(s.name) ?? [], present, chosen)
  const layoutSignals = signals.filter(inLayout)
  const active = layoutSignals.filter((s) => s.decodable)
  const hidden = signals.length - layoutSignals.length
  const tableSignals = showAll ? signals : layoutSignals
  const receivers = [...new Set(signals.flatMap((s) => s.receivers ?? []))]
  const switchByName = new Map(layout.switches.map((sw) => [sw.signal.name, sw]))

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
        {shown.length > 0 && (
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
            <span className="text-muted-foreground">Layout when</span>
            {shown.map((sw) => (
              <div key={sw.signal.name} className="flex min-w-0 items-center gap-2">
                <span className="font-mono text-xs">{sw.signal.name}</span>
                <span className="text-muted-foreground">=</span>
                <MuxControl
                  sw={sw}
                  dependents={(v) =>
                    signals
                      .filter((d) =>
                        (layout.conditions.get(d.name) ?? []).some(
                          (c) => c.switch === sw.signal.name && c.ranges.some((r) => v >= r.low && v <= r.high),
                        ),
                      )
                      .map((d) => d.name)
                  }
                  value={chosen.get(sw.signal.name) ?? sw.values[0]}
                  onChange={(v) => setPicked((p) => ({ ...p, [sw.signal.name]: v }))}
                />
              </div>
            ))}
          </div>
        )}
        {message.size > 0 ? (
          <BitLayout size={message.size} signals={active} highlighted={highlighted} onHighlight={setHighlighted} />
        ) : (
          <p className="text-sm text-muted-foreground">This message has no payload.</p>
        )}
        {hidden > 0 && (
          <p className="text-xs text-muted-foreground">
            {showAll
              ? `Showing every signal; ${hidden} belong to other layouts. `
              : `${hidden} ${hidden === 1 ? 'signal belongs' : 'signals belong'} to other layouts. `}
            <button type="button" onClick={() => setShowAll((v) => !v)} className="text-hud hover:underline">
              {showAll ? 'Show this layout only' : 'Show all signals'}
            </button>
          </p>
        )}
      </div>

      {tableSignals.length > 0 && (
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
            {tableSignals.map((s) => (
              <SignalRow
                key={s.name}
                signal={s}
                conditions={(layout.conditions.get(s.name) ?? []).map(
                  (c) => `${c.switch} = ${c.ranges.map((r) => formatRange(switchByName.get(c.switch), r)).join(', ')}`,
                )}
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

const maxSegments = 6
const maxSegmentChars = 48

type MuxOption = { value: number; label: string; description: string | undefined; signals: string[] }

function MuxControl({
  sw,
  value,
  dependents,
  onChange,
}: {
  sw: MuxSwitch
  value: number
  dependents: (value: number) => string[]
  onChange: (value: number) => void
}) {
  const options: MuxOption[] = sw.values.map((v) => ({
    value: v,
    label: formatMuxValue(sw, v),
    description: muxDescription(sw, v),
    signals: dependents(v),
  }))
  if (options.length === 1) {
    const [only] = options
    return (
      <span className="rounded-md border px-2.5 py-1 font-mono text-xs">
        {only.label}
        {only.description && <span className="font-sans text-muted-foreground"> · {only.description}</span>}
      </span>
    )
  }
  const segmentLabels = options.map((o) => (o.description ? `${o.label} · ${o.description}` : o.label))
  if (options.length <= maxSegments && segmentLabels.join('').length <= maxSegmentChars) {
    return (
      <Segmented
        label={`${sw.signal.name} value`}
        value={String(value)}
        options={options.map((o, i) => ({ value: String(o.value), label: segmentLabels[i] }))}
        onChange={(v) => onChange(Number(v))}
        className="h-8 font-mono text-xs"
      />
    )
  }
  return <MuxPicker sw={sw} options={options} value={value} onChange={onChange} />
}

function MuxPicker({
  sw,
  options,
  value,
  onChange,
}: {
  sw: MuxSwitch
  options: MuxOption[]
  value: number
  onChange: (value: number) => void
}) {
  const [query, setQuery] = useState('')
  const q = query.trim().toLowerCase()
  const visible = q
    ? options.filter(
        (o) =>
          o.label.toLowerCase().includes(q) ||
          String(o.value).includes(q) ||
          o.description?.toLowerCase().includes(q) ||
          o.signals.some((name) => name.toLowerCase().includes(q)),
      )
    : options
  const index = options.findIndex((o) => o.value === value)
  const current = options[index]

  return (
    <div className="flex items-center gap-1">
      <DropdownMenu onOpenChange={(open) => !open && setQuery('')}>
        <DropdownMenuTrigger asChild>
          <Button variant="outline" size="sm" className="min-w-0 font-mono text-xs">
            <span className="truncate">
              {current?.label}
              {current?.description && (
                <span className="font-sans text-muted-foreground"> · {current.description}</span>
              )}
            </span>
            <ChevronDown className="text-muted-foreground" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-96 p-0">
          <div className="border-b p-1">
            <SearchInput
              autoFocus
              placeholder={`Search ${options.length} values and their signals`}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key !== 'ArrowDown' && e.key !== 'Escape') e.stopPropagation()
              }}
            />
          </div>
          <div className="max-h-80 overflow-y-auto p-1">
            {visible.length === 0 ? (
              <p className="px-2 py-1.5 text-sm text-muted-foreground">No values match.</p>
            ) : (
              visible.map((o) => (
                <DropdownMenuItem
                  key={o.value}
                  selected={o.value === value}
                  onSelect={() => onChange(o.value)}
                  className="items-start"
                >
                  <span className="pt-px font-mono text-xs">{o.label}</span>
                  <span className="min-w-0 flex-1">
                    {o.description && <span className="block truncate">{o.description}</span>}
                    <span className="block truncate font-mono text-[11px] text-muted-foreground">
                      {summarize(o.signals, q)}
                    </span>
                  </span>
                </DropdownMenuItem>
              ))
            )}
          </div>
        </DropdownMenuContent>
      </DropdownMenu>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={`Previous ${sw.signal.name} value`}
        disabled={index <= 0}
        onClick={() => onChange(options[index - 1].value)}
      >
        <ChevronLeft />
      </Button>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={`Next ${sw.signal.name} value`}
        disabled={index >= options.length - 1}
        onClick={() => onChange(options[index + 1].value)}
      >
        <ChevronRight />
      </Button>
      <span className="font-mono text-xs text-muted-foreground tabular-nums">
        {index + 1} of {options.length}
      </span>
    </div>
  )
}

function SignalRow({
  signal: s,
  conditions,
  dimmed,
  highlighted,
  onHighlight,
}: {
  signal: DBCSignal
  conditions: string[]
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
          {conditions.map((c) => (
            <Badge key={c} variant="outline" className="font-mono">
              When {c}
            </Badge>
          ))}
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

function summarize(names: string[], query: string) {
  if (names.length === 0) return 'No signals'
  const ordered = query
    ? [...names].sort((a, b) => +!a.toLowerCase().includes(query) - +!b.toLowerCase().includes(query))
    : names
  return ordered.length <= 2 ? ordered.join(', ') : `${ordered.slice(0, 2).join(', ')} +${ordered.length - 2}`
}

function muxDescription(sw: MuxSwitch, value: number) {
  return sw.signal.value_descriptions?.find((v) => v.value === value)?.description
}

function formatRange(sw: MuxSwitch | undefined, r: MuxRange) {
  return r.low === r.high ? formatMuxValue(sw, r.low) : `${formatMuxValue(sw, r.low)}–${formatMuxValue(sw, r.high)}`
}
