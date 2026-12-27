import { Check } from 'lucide-react'
import { useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode } from 'react'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { qualityLabel, type QualityState } from '@/lib/quality'
import { cn } from '@/lib/utils'

export type TimeRange = [number, number]

type ScrubberProps = {
  duration: number
  time: number
  buffered: TimeRange[]
  // Downloaded ahead of the buffer but not handed to the player yet.
  downloaded?: TimeRange[]
  // Segments still arriving, filled in as far as they have got.
  downloading?: { range: TimeRange; fraction: number }[]
  // Video times where recorded footage is missing just before, drawn as ticks.
  gaps: number[]
  label: (t: number) => { video: string; real: string | null }
  onSeek: (t: number) => void
}

const clamp = (n: number, min: number, max: number) => Math.min(max, Math.max(min, n))

export function Scrubber({
  duration,
  time,
  buffered,
  downloaded = [],
  downloading = [],
  gaps,
  label,
  onSeek,
}: ScrubberProps) {
  const track = useRef<HTMLDivElement>(null)
  const [hover, setHover] = useState<number | null>(null)
  const [dragging, setDragging] = useState(false)
  const span = duration > 0 ? duration : 1
  const pct = (t: number) => `${(clamp(t, 0, span) / span) * 100}%`

  const at = (clientX: number) => {
    const rect = track.current!.getBoundingClientRect()
    return clamp((clientX - rect.left) / rect.width, 0, 1) * span
  }
  const down = (e: PointerEvent<HTMLDivElement>) => {
    e.currentTarget.setPointerCapture(e.pointerId)
    setDragging(true)
    const t = at(e.clientX)
    setHover(t)
    onSeek(t)
  }
  const move = (e: PointerEvent<HTMLDivElement>) => {
    const t = at(e.clientX)
    setHover(t)
    if (dragging) onSeek(t)
  }
  const up = (e: PointerEvent<HTMLDivElement>) => {
    e.currentTarget.releasePointerCapture(e.pointerId)
    setDragging(false)
  }
  const key = (e: KeyboardEvent<HTMLDivElement>) => {
    const step = e.shiftKey ? 1 : 5
    if (e.key === 'ArrowLeft') onSeek(clamp(time - step, 0, span))
    else if (e.key === 'ArrowRight') onSeek(clamp(time + step, 0, span))
    else if (e.key === 'Home') onSeek(0)
    else if (e.key === 'End') onSeek(span)
    else return
    e.preventDefault()
  }

  const shown = hover ?? (dragging ? time : null)
  const tip = shown == null ? null : label(shown)

  return (
    <div
      ref={track}
      role="slider"
      tabIndex={0}
      aria-label="Seek"
      aria-valuemin={0}
      aria-valuemax={span}
      aria-valuenow={time}
      aria-valuetext={label(time).video}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onPointerLeave={() => !dragging && setHover(null)}
      onKeyDown={key}
      className="group relative flex h-6 cursor-pointer touch-none items-center outline-none"
    >
      <div className="relative h-1 w-full overflow-hidden rounded-full bg-white/15 transition-[height] group-hover:h-1.5 group-focus-visible:h-1.5">
        {downloaded.map(([start, end]) => (
          <div
            key={`d${start}`}
            className="absolute inset-y-0 bg-white/25"
            style={{ left: pct(start), width: `calc(${pct(end)} - ${pct(start)})` }}
          />
        ))}
        {downloading.map(({ range: [start, end], fraction }) => (
          <div
            key={`p${start}`}
            className="absolute inset-y-0 bg-white/25"
            style={{ left: pct(start), width: `calc((${pct(end)} - ${pct(start)}) * ${fraction})` }}
          />
        ))}
        {buffered.map(([start, end]) => (
          <div
            key={start}
            className="absolute inset-y-0 bg-white/40"
            style={{ left: pct(start), width: `calc(${pct(end)} - ${pct(start)})` }}
          />
        ))}
        <div className="absolute inset-y-0 left-0 bg-hud" style={{ width: pct(time) }} />
        {gaps.map((t) => (
          <div key={t} className="absolute inset-y-0 w-0.5 -translate-x-1/2 bg-black" style={{ left: pct(t) }} />
        ))}
      </div>
      <div
        className={cn(
          'pointer-events-none absolute size-3 -translate-x-1/2 rounded-full bg-hud shadow transition-transform',
          dragging ? 'scale-125' : 'scale-0 group-hover:scale-100 group-focus-visible:scale-100',
        )}
        style={{ left: pct(time) }}
      />
      {shown != null && tip && (
        <div
          className="pointer-events-none absolute bottom-full mb-2 -translate-x-1/2 rounded-md border bg-panel-raised px-2 py-1 text-center font-mono text-[11px] whitespace-nowrap text-foreground tabular-nums shadow-md"
          style={{ left: `clamp(56px, ${pct(shown)}, calc(100% - 56px))` }}
        >
          <div>{tip.video}</div>
          {tip.real && <div className="text-muted-foreground">{tip.real}</div>}
        </div>
      )}
      {shown != null && (
        <div
          className="pointer-events-none absolute top-1/2 h-3 w-px -translate-y-1/2 bg-white/70"
          style={{ left: pct(shown) }}
        />
      )}
    </div>
  )
}

type ControlButtonProps = { label: string; onClick: () => void; children: ReactNode }

export function ControlButton({ label, onClick, children }: ControlButtonProps) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      onClick={onClick}
      className="inline-flex size-8 items-center justify-center rounded-md text-white/90 outline-none hover:bg-white/10 hover:text-white focus-visible:ring-2 focus-visible:ring-hud [&>svg]:size-4"
    >
      {children}
    </button>
  )
}

type QualityMenuProps = { state: QualityState; onSelect: (level: number) => void }

export function QualityMenu({ state, onSelect }: QualityMenuProps) {
  if (state.options.length === 0) return null
  const items = [{ level: -1, label: 'Auto' }, ...state.options]
  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger
        aria-label="Quality"
        title="Quality"
        className="inline-flex h-8 items-center rounded-md px-2 font-mono text-xs text-white/90 tabular-nums outline-none hover:bg-white/10 hover:text-white focus-visible:ring-2 focus-visible:ring-hud"
      >
        {qualityLabel(state)}
      </DropdownMenuTrigger>
      {/* In full screen only the full screen element is visible, so the menu renders there. */}
      <DropdownMenuContent
        align="end"
        side="top"
        container={(document.fullscreenElement as HTMLElement | null) ?? undefined}
        className="w-40"
      >
        {items.map((o) => (
          <DropdownMenuItem key={o.level} onSelect={() => onSelect(o.level)}>
            <span className="flex-1">{o.label}</span>
            {o.level === state.selected && <Check className="stroke-3" />}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
