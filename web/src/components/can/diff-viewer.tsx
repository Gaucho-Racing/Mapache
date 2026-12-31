import { ChevronRight, Minus, Pencil, Plus, TriangleAlert } from 'lucide-react'
import { useState } from 'react'
import { SearchInput } from '@/components/app/filters'
import { Segmented } from '@/components/ui/segmented'
import { formatCANID } from '@/lib/can'
import {
  describeSignal,
  type ChangeKind,
  type DBCDiff,
  type FieldChange,
  type MessageDiff,
  type Tally,
} from '@/lib/dbc-diff'
import { cn } from '@/lib/utils'

type Filter = 'all' | ChangeKind

const kindLabel: Record<ChangeKind, string> = { added: 'Added', removed: 'Removed', changed: 'Changed' }
const autoExpand = 12

export function DiffViewer({ diff }: { diff: DBCDiff }) {
  const [query, setQuery] = useState('')
  const [filter, setFilter] = useState<Filter>('all')
  const [toggled, setToggled] = useState<Set<string>>(new Set())

  const q = query.trim().toLowerCase()
  const visible = diff.messages.filter((m) => {
    if (filter !== 'all' && m.kind !== filter) return false
    if (!q) return true
    const msg = m.after ?? m.before!
    return (
      msg.name.toLowerCase().includes(q) ||
      (m.before?.name.toLowerCase().includes(q) ?? false) ||
      formatCANID(msg).toLowerCase().includes(q) ||
      m.signals.some((s) => s.name.toLowerCase().includes(q))
    )
  })
  const expandedByDefault = visible.length <= autoExpand
  const isOpen = (key: string) => toggled.has(key) !== expandedByDefault
  const toggle = (key: string) =>
    setToggled((prev) => {
      const next = new Set(prev)
      if (next.has(key)) next.delete(key)
      else next.add(key)
      return next
    })

  const nothing = diff.messages.length === 0 && diff.nodes.added.length === 0 && diff.nodes.removed.length === 0

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-px overflow-hidden rounded-lg border bg-border md:grid-cols-4">
        <TallyCell label="Messages" tally={diff.messageTally} />
        <TallyCell label="Signals" tally={diff.signalTally} />
        <div className="bg-panel p-3">
          <div className="text-xs text-muted-foreground">Nodes</div>
          <TallyLine tally={{ added: diff.nodes.added.length, removed: diff.nodes.removed.length, changed: 0 }} />
          {(diff.nodes.added.length > 0 || diff.nodes.removed.length > 0) && (
            <div className="mt-1 truncate font-mono text-[11px] text-muted-foreground">
              {[...diff.nodes.added.map((n) => `+${n}`), ...diff.nodes.removed.map((n) => `−${n}`)].join(' ')}
            </div>
          )}
        </div>
        <div className="bg-panel p-3">
          <div className="text-xs text-muted-foreground">Warnings</div>
          <div className="mt-1 font-mono text-sm tabular-nums">
            <span className={cn(diff.warnings.added.length > 0 && 'text-status-warning')}>
              +{diff.warnings.added.length}
            </span>
            <span className="ml-2 text-muted-foreground">−{diff.warnings.resolved.length}</span>
          </div>
        </div>
      </div>

      {diff.warnings.added.length > 0 && (
        <div className="space-y-1 rounded-lg border p-3 text-xs">
          <p className="flex items-center gap-2 font-medium">
            <TriangleAlert className="size-3.5 text-status-warning" />
            New warnings
          </p>
          <ul className="space-y-0.5 font-mono text-muted-foreground">
            {diff.warnings.added.map((w, i) => (
              <li key={i}>
                <span className="text-subtle-foreground">line {w.line}</span> {w.message}
              </li>
            ))}
          </ul>
        </div>
      )}

      {nothing ? (
        <p className="rounded-lg border border-dashed p-6 text-center text-sm text-muted-foreground">
          No messages, signals, or nodes changed. Only formatting, comments outside messages or attributes differ; see
          the file view.
        </p>
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-2">
            <SearchInput
              placeholder="Search messages, IDs, and signals"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              className="w-full sm:w-72"
            />
            <Segmented
              label="Show"
              value={filter}
              options={[
                { value: 'all', label: `All ${diff.messages.length}` },
                { value: 'added', label: `Added ${diff.messageTally.added}` },
                { value: 'removed', label: `Removed ${diff.messageTally.removed}` },
                { value: 'changed', label: `Changed ${diff.messageTally.changed}` },
              ]}
              onChange={setFilter}
              className="h-8"
            />
          </div>
          {visible.length === 0 ? (
            <p className="text-sm text-muted-foreground">No changed messages match.</p>
          ) : (
            <div className="space-y-2">
              {visible.map((m) => (
                <MessageCard key={m.key} diff={m} open={isOpen(m.key)} onToggle={() => toggle(m.key)} />
              ))}
            </div>
          )}
        </>
      )}
    </div>
  )
}

function TallyCell({ label, tally }: { label: string; tally: Tally }) {
  return (
    <div className="bg-panel p-3">
      <div className="text-xs text-muted-foreground">{label}</div>
      <TallyLine tally={tally} />
    </div>
  )
}

function TallyLine({ tally }: { tally: Tally }) {
  return (
    <div className="mt-1 flex gap-3 font-mono text-sm tabular-nums">
      <span className={cn(tally.added ? 'text-diff-added' : 'text-subtle-foreground')}>+{tally.added}</span>
      <span className={cn(tally.removed ? 'text-diff-removed' : 'text-subtle-foreground')}>−{tally.removed}</span>
      <span className={cn(tally.changed ? 'text-foreground' : 'text-subtle-foreground')}>~{tally.changed}</span>
    </div>
  )
}

export function KindIcon({ kind, className }: { kind: ChangeKind; className?: string }) {
  const Icon = kind === 'added' ? Plus : kind === 'removed' ? Minus : Pencil
  return (
    <Icon
      aria-label={kindLabel[kind]}
      className={cn(
        'size-3.5 shrink-0',
        kind === 'added' && 'text-diff-added',
        kind === 'removed' && 'text-diff-removed',
        kind === 'changed' && 'text-muted-foreground',
        className,
      )}
    />
  )
}

function MessageCard({ diff, open, onToggle }: { diff: MessageDiff; open: boolean; onToggle: () => void }) {
  const msg = diff.after ?? diff.before!
  const renamed = diff.before && diff.after && diff.before.name !== diff.after.name
  const counts = { added: 0, removed: 0, changed: 0 }
  for (const s of diff.signals) counts[s.kind]++

  return (
    <section
      className={cn(
        'overflow-hidden rounded-xl border bg-panel shadow-xs',
        diff.kind === 'added' && 'border-diff-added/40',
        diff.kind === 'removed' && 'border-diff-removed/40',
      )}
    >
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        className="flex w-full items-center gap-3 px-4 py-3 text-left outline-none focus-visible:bg-muted/50"
      >
        <ChevronRight
          className={cn('size-4 shrink-0 text-muted-foreground transition-transform', open && 'rotate-90')}
        />
        <KindIcon kind={diff.kind} />
        <span className="font-mono text-xs text-muted-foreground">{formatCANID(msg)}</span>
        <span className="min-w-0 truncate font-medium">
          {renamed ? (
            <>
              <span className="text-muted-foreground line-through">{diff.before!.name}</span> {diff.after!.name}
            </>
          ) : (
            msg.name
          )}
        </span>
        <span className="ml-auto shrink-0 text-xs text-muted-foreground">{kindLabel[diff.kind]}</span>
        {diff.signals.length > 0 && (
          <span className="flex shrink-0 gap-2 font-mono text-xs tabular-nums">
            {counts.added > 0 && <span className="text-diff-added">+{counts.added}</span>}
            {counts.removed > 0 && <span className="text-diff-removed">−{counts.removed}</span>}
            {counts.changed > 0 && <span>~{counts.changed}</span>}
          </span>
        )}
      </button>
      {open && (
        <div className="space-y-3 border-t px-4 py-3">
          {diff.changes.length > 0 && <Changes changes={diff.changes} />}
          {diff.kind !== 'changed' && (
            <p className="text-xs text-muted-foreground">
              {msg.size} bytes · sent by {msg.transmitter || 'no node'}
              {msg.cycle_time_ms ? ` · every ${msg.cycle_time_ms} ms` : ''}
            </p>
          )}
          {diff.signals.length > 0 && (
            <ul className="divide-y rounded-md border">
              {diff.signals.map((s) => (
                <li key={`${s.kind}-${s.name}`} className="space-y-1.5 px-3 py-2">
                  <div className="flex items-center gap-2">
                    <KindIcon kind={s.kind} />
                    <span
                      className={cn(
                        'font-mono text-xs font-medium',
                        s.kind === 'removed' && 'text-muted-foreground line-through',
                      )}
                    >
                      {s.name}
                    </span>
                    {s.kind !== 'changed' && (
                      <span className="truncate text-xs text-muted-foreground">
                        {describeSignal((s.after ?? s.before)!)}
                      </span>
                    )}
                  </div>
                  {s.changes.length > 0 && <Changes changes={s.changes} />}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </section>
  )
}

function Changes({ changes }: { changes: FieldChange[] }) {
  return (
    <dl className="grid grid-cols-[7rem_minmax(0,1fr)] gap-x-3 gap-y-1 text-xs">
      {changes.map((c) => (
        <div key={c.field} className="contents">
          <dt className="text-muted-foreground">{c.field}</dt>
          <dd className="min-w-0 font-mono break-words">
            <span className="bg-diff-removed/10 text-muted-foreground line-through decoration-diff-removed/60">
              {c.before || 'empty'}
            </span>
            <span className="mx-1.5 text-subtle-foreground">→</span>
            <span className="bg-diff-added/10">{c.after || 'empty'}</span>
          </dd>
        </div>
      ))}
    </dl>
  )
}
