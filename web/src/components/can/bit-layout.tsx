import { signalBits, type DBCSignal } from '@/lib/can'
import { cn } from '@/lib/utils'

type Run = { signal: DBCSignal | null; from: number; span: number; lsb: boolean; msb: boolean }
type Block = { kind: 'byte'; byte: number; runs: Run[] } | { kind: 'gap'; from: number; to: number }

const minCollapsedBytes = 3

// BitLayout draws a message's payload as one row per byte, bit 7 on the left,
// the way DBC editors show it.
export function BitLayout({
  size,
  signals,
  highlighted,
  onHighlight,
}: {
  size: number
  signals: DBCSignal[]
  highlighted: string | null
  onHighlight: (name: string | null) => void
}) {
  const owner = new Map<number, DBCSignal>()
  const ends = new Map<number, 'lsb' | 'msb' | 'both'>()
  for (const signal of signals) {
    const bits = signalBits(signal)
    for (const bit of bits) if (!owner.has(bit)) owner.set(bit, signal)
    const lsb = bits[0]
    const msb = bits[bits.length - 1]
    ends.set(lsb, lsb === msb ? 'both' : 'lsb')
    if (lsb !== msb) ends.set(msb, 'msb')
  }

  const rows = Array.from({ length: size }, (_, byte) => {
    const runs: Run[] = []
    for (let col = 0; col < 8; col++) {
      const bit = byte * 8 + (7 - col)
      const signal = owner.get(bit) ?? null
      const end = signal ? ends.get(bit) : undefined
      const last = runs[runs.length - 1]
      if (last && last.signal === signal && signal !== null) {
        last.span++
      } else {
        runs.push({ signal, from: col, span: 1, lsb: false, msb: false })
      }
      const run = runs[runs.length - 1]
      if (end === 'lsb' || end === 'both') run.lsb = true
      if (end === 'msb' || end === 'both') run.msb = true
    }
    return runs
  })

  const blocks: Block[] = []
  for (let byte = 0; byte < size;) {
    let end = byte
    while (end < size && rows[end].every((r) => r.signal === null)) end++
    if (end - byte >= minCollapsedBytes) {
      blocks.push({ kind: 'gap', from: byte, to: end - 1 })
      byte = end
    } else {
      blocks.push({ kind: 'byte', byte, runs: rows[byte] })
      byte++
    }
  }

  return (
    <div className="overflow-x-auto">
      <div className="grid min-w-[32rem] grid-cols-[2.5rem_repeat(8,minmax(0,1fr))] gap-1 font-mono text-[11px]">
        <div />
        {Array.from({ length: 8 }, (_, col) => (
          <div key={col} className="pb-0.5 text-center text-subtle-foreground">
            {7 - col}
          </div>
        ))}
        {blocks.map((b) =>
          b.kind === 'gap' ? (
            <Gap key={b.from} from={b.from} to={b.to} />
          ) : (
            <Row key={b.byte} byte={b.byte} runs={b.runs} highlighted={highlighted} onHighlight={onHighlight} />
          ),
        )}
      </div>
    </div>
  )
}

function Row({
  byte,
  runs,
  highlighted,
  onHighlight,
}: {
  byte: number
  runs: Run[]
  highlighted: string | null
  onHighlight: (name: string | null) => void
}) {
  return (
    <>
      <div className="flex items-center justify-end pr-1 text-subtle-foreground tabular-nums">{byte}</div>
      {runs.map((run) =>
        run.signal ? (
          <button
            key={run.from}
            type="button"
            title={`${run.signal.name} · start bit ${run.signal.start_bit}, ${run.signal.size} bits`}
            style={{ gridColumn: `${run.from + 2} / span ${run.span}` }}
            onMouseEnter={() => onHighlight(run.signal!.name)}
            onMouseLeave={() => onHighlight(null)}
            onFocus={() => onHighlight(run.signal!.name)}
            onBlur={() => onHighlight(null)}
            className={cn(
              'relative flex h-8 min-w-0 items-center justify-center rounded-md border bg-panel-raised px-1.5 outline-none',
              highlighted === run.signal.name && 'border-hud bg-hud/15 text-foreground',
              highlighted !== null && highlighted !== run.signal.name && 'text-muted-foreground',
            )}
          >
            <span className="truncate">{run.signal.name}</span>
            {run.msb && <End side="left" label="most significant bit" />}
            {run.lsb && <End side="right" label="least significant bit" />}
          </button>
        ) : (
          <div
            key={run.from}
            style={{ gridColumn: `${run.from + 2} / span 1` }}
            className="h-8 rounded-md border border-dashed border-border/70"
          />
        ),
      )}
    </>
  )
}

function Gap({ from, to }: { from: number; to: number }) {
  return (
    <>
      <div className="flex items-center justify-end pr-1 text-subtle-foreground tabular-nums">
        {from}–{to}
      </div>
      <div className="col-span-8 flex h-8 items-center justify-center rounded-md border border-dashed border-border/70 font-sans text-xs text-subtle-foreground">
        {to - from + 1} unused bytes
      </div>
    </>
  )
}

function End({ side, label }: { side: 'left' | 'right'; label: string }) {
  return (
    <span
      aria-label={label}
      className={cn(
        'absolute top-1/2 size-1 -translate-y-1/2 rounded-full bg-muted-foreground',
        side === 'left' ? 'left-1' : 'right-1',
      )}
    />
  )
}
