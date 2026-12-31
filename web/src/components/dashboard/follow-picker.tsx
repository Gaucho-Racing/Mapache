import { ChevronDown } from 'lucide-react'
import { Popover as PopoverPrimitive } from 'radix-ui'
import { useRef, useState, type KeyboardEvent, type PointerEvent as ReactPointerEvent } from 'react'
import { Input } from '@/components/ui/input'
import type { Follow } from '@/hooks/use-cursor'
import { cn } from '@/lib/utils'

const stops = [0, 5, 10, 15, 30, 45, 60, 120, 180, 300, 600, 900, 1800, 3600].map((s) => s * 1000)
const maxSpan = stops[stops.length - 1]
const presets: Follow[] = [
  { before: 30_000, after: 0 },
  { before: 60_000, after: 0 },
  { before: 60_000, after: 30_000 },
  { before: 120_000, after: 30_000 },
  { before: 300_000, after: 60_000 },
  { before: 600_000, after: 120_000 },
]
const fallback: Follow = { before: 60_000, after: 0 }

function spanLabel(ms: number) {
  const s = Math.round(ms / 1000)
  if (s === 0) return '0s'
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const rest = s % 60
  return [h && `${h}h`, m && `${m}m`, rest && `${rest}s`].filter(Boolean).join(' ')
}

const units: Record<string, number> = { ms: 1, s: 1000, m: 60_000, h: 3_600_000 }

function parseSpan(text: string): number | null {
  const t = text.trim().toLowerCase().replace(/\s+/g, '')
  if (/^\d+(\.\d+)?$/.test(t)) return Number(t) * 1000
  const parts = [...t.matchAll(/(\d+(?:\.\d+)?)(ms|s|m|h)/g)]
  if (parts.length === 0 || parts.map((p) => p[0]).join('') !== t) return null
  return Math.round(parts.reduce((sum, p) => sum + Number(p[1]) * units[p[2]], 0))
}

const nearestStop = (ms: number) =>
  stops.reduce((best, s, i) => (Math.abs(s - ms) < Math.abs(stops[best] - ms) ? i : best), 0)

const ratioOf = (ms: number) => {
  const i = stops.findIndex((s) => s >= ms)
  if (i <= 0) return 0
  return (i - 1 + (ms - stops[i - 1]) / (stops[i] - stops[i - 1])) / (stops.length - 1)
}

export function FollowPicker({ value, onChange }: { value: Follow | null; onChange: (f: Follow | null) => void }) {
  const [last, setLast] = useState<Follow>(value ?? fallback)
  const shown = value ?? last

  function set(next: Follow) {
    const f = {
      before: Math.min(maxSpan, Math.max(1000, next.before)),
      after: Math.min(maxSpan, Math.max(0, next.after)),
    }
    setLast(f)
    onChange(f)
  }

  return (
    <PopoverPrimitive.Root>
      <PopoverPrimitive.Trigger className="flex h-8 shrink-0 items-center gap-1 rounded-md px-2 text-xs outline-none hover:bg-muted focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=open]:bg-muted">
        <span className="text-muted-foreground">Follow</span>
        <span className="font-mono tabular-nums">
          {value ? `−${spanLabel(value.before)}${value.after ? ` +${spanLabel(value.after)}` : ''}` : 'all'}
        </span>
        <ChevronDown className="size-3.5 text-muted-foreground" />
      </PopoverPrimitive.Trigger>
      <PopoverPrimitive.Portal>
        <PopoverPrimitive.Content
          align="start"
          sideOffset={6}
          className="z-50 w-80 rounded-lg border bg-popover p-3 text-popover-foreground shadow-md"
        >
          <p className="text-sm font-medium">Follow the playhead</p>
          <p className="mt-0.5 text-xs text-muted-foreground">
            While replaying, widgets only use readings from before the playhead. Time after it only extends chart axes.
          </p>
          <Track value={shown} active={value !== null} onChange={set} />
          <div className="grid grid-cols-2 gap-2">
            <SpanField label="Before" value={shown.before} onCommit={(ms) => set({ ...shown, before: ms })} />
            <SpanField label="After" value={shown.after} onCommit={(ms) => set({ ...shown, after: ms })} />
          </div>
          <div className="mt-3 grid grid-cols-3 gap-1">
            {presets.map((p) => {
              const active = value?.before === p.before && value.after === p.after
              return (
                <button
                  key={`${p.before}:${p.after}`}
                  type="button"
                  onClick={() => set(p)}
                  className={cn(
                    'rounded-md px-2 py-1.5 font-mono text-[11px] tabular-nums outline-none hover:bg-muted focus-visible:bg-muted',
                    active ? 'bg-muted font-medium text-foreground' : 'text-muted-foreground',
                  )}
                >
                  −{spanLabel(p.before)}
                  {p.after ? ` +${spanLabel(p.after)}` : ''}
                </button>
              )
            })}
          </div>
          <button
            type="button"
            onClick={() => onChange(null)}
            className={cn(
              'mt-2 flex w-full items-center rounded-md px-2 py-1.5 text-left text-sm outline-none hover:bg-muted focus-visible:bg-muted',
              value === null && 'bg-muted font-medium',
            )}
          >
            Whole range
          </button>
        </PopoverPrimitive.Content>
      </PopoverPrimitive.Portal>
    </PopoverPrimitive.Root>
  )
}

// Track lays both spans out from the playhead on a stepped scale, so short
// and long windows get the same room, and drags snap to the stops.
function Track({ value, active, onChange }: { value: Follow; active: boolean; onChange: (f: Follow) => void }) {
  const ref = useRef<HTMLDivElement>(null)
  const left = 50 - 50 * ratioOf(value.before)
  const right = 50 + 50 * ratioOf(value.after)

  function drag(side: 'before' | 'after') {
    return (e: ReactPointerEvent<HTMLSpanElement>) => {
      e.preventDefault()
      e.currentTarget.setPointerCapture(e.pointerId)
      const box = ref.current!.getBoundingClientRect()
      const move = (ev: PointerEvent) => {
        const offset = Math.min(1, Math.abs((ev.clientX - box.left) / box.width - 0.5) * 2)
        const ms = stops[Math.round(offset * (stops.length - 1))]
        onChange({ ...value, [side]: ms })
      }
      const end = () => {
        window.removeEventListener('pointermove', move)
        window.removeEventListener('pointerup', end)
      }
      window.addEventListener('pointermove', move)
      window.addEventListener('pointerup', end)
    }
  }

  function key(side: 'before' | 'after') {
    return (e: KeyboardEvent<HTMLSpanElement>) => {
      const outward = side === 'before' ? 'ArrowLeft' : 'ArrowRight'
      const inward = side === 'before' ? 'ArrowRight' : 'ArrowLeft'
      if (e.key !== outward && e.key !== inward) return
      e.preventDefault()
      const i = nearestStop(value[side]) + (e.key === outward ? 1 : -1)
      onChange({ ...value, [side]: stops[Math.min(stops.length - 1, Math.max(0, i))] })
    }
  }

  const handle = (side: 'before' | 'after', at: number) => (
    <span
      role="slider"
      tabIndex={0}
      aria-label={side === 'before' ? 'Window before the playhead' : 'Window after the playhead'}
      aria-valuemin={0}
      aria-valuemax={maxSpan}
      aria-valuenow={value[side]}
      aria-valuetext={spanLabel(value[side])}
      onPointerDown={drag(side)}
      onKeyDown={key(side)}
      className="absolute top-1/2 h-6 w-2.5 -translate-x-1/2 -translate-y-1/2 cursor-ew-resize touch-none rounded-sm border bg-panel-raised shadow-xs outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
      style={{ left: `${at}%` }}
    />
  )

  return (
    <div className="my-4 px-1.5">
      <div ref={ref} className="relative h-8">
        <div className="absolute inset-x-0 top-1/2 h-px -translate-y-1/2 bg-border" />
        <div
          className={cn('absolute inset-y-1.5 rounded-l-sm', active ? 'bg-hud/25' : 'bg-muted')}
          style={{ left: `${left}%`, width: `${50 - left}%` }}
        />
        <div
          className={cn(
            'absolute inset-y-1.5 rounded-r-sm border border-l-0 border-dashed',
            active ? 'border-hud/40' : 'border-border',
          )}
          style={{ left: '50%', width: `${right - 50}%` }}
        />
        <div className="absolute inset-y-0 left-1/2 w-px -translate-x-1/2 bg-hud" />
        {handle('before', left)}
        {handle('after', right)}
      </div>
      <div className="mt-1 flex justify-between font-mono text-[10px] text-subtle-foreground tabular-nums">
        <span>−{spanLabel(maxSpan)}</span>
        <span className="text-hud">playhead</span>
        <span>+{spanLabel(maxSpan)}</span>
      </div>
    </div>
  )
}

function SpanField({ label, value, onCommit }: { label: string; value: number; onCommit: (ms: number) => void }) {
  const [text, setText] = useState<string | null>(null)
  const parsed = text === null ? value : parseSpan(text)
  const commit = () => {
    if (text !== null && parsed !== null) onCommit(parsed)
    setText(null)
  }
  return (
    <label className="text-xs text-muted-foreground">
      {label}
      <Input
        value={text ?? spanLabel(value)}
        onChange={(e) => setText(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => {
          if (e.key === 'Enter') commit()
          if (e.key === 'Escape') setText(null)
        }}
        aria-invalid={parsed === null}
        className="mt-1 h-8 font-mono tabular-nums"
      />
    </label>
  )
}
