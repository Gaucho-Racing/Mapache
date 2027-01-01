import { Combine } from 'lucide-react'
import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react'
import { linear, tickFormat, timeTicks, useWidth } from '@/components/charts/scale'
import { formatDuration } from '@/lib/format'
import { cn } from '@/lib/utils'

export type TrackSession = { id: string; label: string; from: number; to: number; current?: boolean }

export type TrackTrace = { x: number[]; y: (number | null)[]; max: number }

type SessionTrackProps = {
  window: [number, number]
  sessions: TrackSession[]
  data: [number, number][]
  trace?: TrackTrace
  video?: [number, number][]
  cursor?: number
  editable?: boolean
  onSeek?: (ms: number) => void
  onOpen?: (id: string) => void
  onRetime?: (id: string, from: number, to: number) => Promise<unknown>
  onSplit?: (id: string, at: number) => Promise<unknown>
  onMerge?: (a: string, b: string) => Promise<unknown>
  onCreate?: (from: number, to: number) => Promise<unknown>
  onZoom?: (window: [number, number]) => void
  className?: string
}

type Drag =
  | { kind: 'edge'; id: string; side: 'from' | 'to'; min: number; max: number; from: number; to: number }
  | { kind: 'create'; anchor: number; min: number; max: number; from: number; to: number }
  | { kind: 'press'; x: number; t: number; id: string | null }
  | { kind: 'seek' }

type Span = { id: string; from: number; to: number }

const snapPx = 8
const dragPx = 4
const minSpanMs = 1000

const hoverFormat = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit', second: '2-digit' })

// SessionTrack draws sessions over when data exists and lets them be edited in
// place: drag an edge to retime, drag empty space to add, press S to split at
// the pointer and use the button between two sessions to merge them. Edges
// snap to the start and end of data, other sessions and the cursor.
export function SessionTrack({
  window: [start, end],
  sessions,
  data,
  trace,
  video = [],
  cursor,
  editable = false,
  onSeek,
  onOpen,
  onRetime,
  onSplit,
  onMerge,
  onCreate,
  onZoom,
  className,
}: SessionTrackProps) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [drag, setDrag] = useState<Drag | null>(null)
  const [pending, setPending] = useState<Span | null>(null)
  const [hover, setHover] = useState<number | null>(null)
  const hovered = useRef(false)
  const sx = linear([start, end], [0, width])
  const span = end - start
  const toTime = (clientX: number) => {
    const box = ref.current!.getBoundingClientRect()
    return start + (Math.min(box.width, Math.max(0, clientX - box.left)) / (box.width || 1)) * span
  }
  const msPerPx = span / (width || 1)

  const shown = sessions
    .map((s) => (pending?.id === s.id ? { ...s, from: pending.from, to: pending.to } : s))
    .map((s) => (drag?.kind === 'edge' && drag.id === s.id ? { ...s, from: drag.from, to: drag.to } : s))
    .sort((a, b) => a.from - b.from)

  const sessionAt = (t: number) => shown.find((s) => t >= s.from && t <= s.to) ?? null

  const snap = (t: number, skip: string | null) => {
    const targets = data.flat()
    for (const s of shown) if (s.id !== skip) targets.push(s.from, s.to)
    if (cursor !== undefined) targets.push(cursor)
    let best = t
    let distance = snapPx * msPerPx
    for (const target of targets) {
      if (Math.abs(target - t) < distance) {
        best = target
        distance = Math.abs(target - t)
      }
    }
    return best
  }

  const bounds = (t: number, skip: string | null): [number, number] => {
    let min = start
    let max = end
    for (const s of shown) {
      if (s.id === skip) continue
      if (s.to <= t) min = Math.max(min, s.to)
      if (s.from >= t) max = Math.min(max, s.from)
    }
    return [min, max]
  }

  const commit = async (work: Promise<unknown> | undefined, span: Span | null) => {
    if (!work) return
    setPending(span)
    try {
      await work
    } finally {
      setPending(null)
    }
  }

  const beginEdge = (event: ReactPointerEvent, s: TrackSession, side: 'from' | 'to') => {
    event.stopPropagation()
    ref.current!.setPointerCapture(event.pointerId)
    const [min, max] = bounds(side === 'from' ? s.from : s.to, s.id)
    setDrag({ kind: 'edge', id: s.id, side, min, max, from: s.from, to: s.to })
  }

  const onPointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (event.button !== 0) return
    event.currentTarget.setPointerCapture(event.pointerId)
    const t = toTime(event.clientX)
    const inside = sessionAt(t)
    if (onCreate && editable && !inside) {
      setDrag({ kind: 'press', x: event.clientX, t, id: null })
    } else if (onOpen && inside) {
      setDrag({ kind: 'press', x: event.clientX, t, id: inside.id })
    } else if (onSeek) {
      setDrag({ kind: 'seek' })
      onSeek(t)
    }
  }

  const onPointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    const t = toTime(event.clientX)
    setHover(t)
    if (!drag) return
    if (drag.kind === 'seek') {
      onSeek?.(t)
    } else if (drag.kind === 'press') {
      if (drag.id === null && Math.abs(event.clientX - drag.x) > dragPx) {
        const [min, max] = bounds(drag.t, null)
        const anchor = snap(drag.t, null)
        setDrag({ kind: 'create', anchor, min, max, from: anchor, to: anchor })
      }
    } else if (drag.kind === 'create') {
      const at = Math.min(drag.max, Math.max(drag.min, snap(t, null)))
      setDrag({ ...drag, from: Math.min(drag.anchor, at), to: Math.max(drag.anchor, at) })
    } else {
      const at = snap(t, drag.id)
      if (drag.side === 'from') {
        setDrag({ ...drag, from: Math.min(drag.to - minSpanMs, Math.max(drag.min, at)) })
        onSeek?.(Math.max(drag.min, at))
      } else {
        setDrag({ ...drag, to: Math.max(drag.from + minSpanMs, Math.min(drag.max, at)) })
        onSeek?.(Math.min(drag.max, at))
      }
    }
  }

  const onPointerUp = () => {
    const d = drag
    setDrag(null)
    if (!d) return
    if (d.kind === 'press' && d.id !== null) {
      onOpen?.(d.id)
    } else if (d.kind === 'create' && d.to - d.from >= minSpanMs) {
      void commit(onCreate?.(d.from, d.to), null)
    } else if (d.kind === 'edge') {
      const original = sessions.find((s) => s.id === d.id)
      if (original && (original.from !== d.from || original.to !== d.to)) {
        void commit(onRetime?.(d.id, d.from, d.to), { id: d.id, from: d.from, to: d.to })
      }
    }
  }

  useEffect(() => {
    if (!editable || !onSplit) return
    const onKey = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null
      if (!hovered.current || hover === null || event.key.toLowerCase() !== 's') return
      if (event.metaKey || event.ctrlKey || event.altKey) return
      if (target?.closest('input, textarea, [contenteditable="true"]')) return
      const s = sessionAt(hover)
      if (!s || hover - s.from < minSpanMs || s.to - hover < minSpanMs) return
      event.preventDefault()
      void onSplit(s.id, Math.round(hover))
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  })

  const zoom = useRef(onZoom)
  const view = useRef<[number, number]>([start, end])
  useEffect(() => {
    zoom.current = onZoom
    view.current = [start, end]
  })
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const onWheel = (event: WheelEvent) => {
      if (!zoom.current) return
      const [from, to] = view.current
      const horizontal = Math.abs(event.deltaX) > Math.abs(event.deltaY)
      if (!event.ctrlKey && !event.metaKey && !horizontal) return
      event.preventDefault()
      const box = el.getBoundingClientRect()
      const perPx = (to - from) / (box.width || 1)
      const at = from + (event.clientX - box.left) * perPx
      const factor = Math.exp(event.deltaY * 0.01)
      const next: [number, number] = horizontal
        ? [from + event.deltaX * perPx, to + event.deltaX * perPx]
        : [at - (at - from) * factor, at + (to - at) * factor]
      view.current = next
      zoom.current(next)
    }
    el.addEventListener('wheel', onWheel, { passive: false })
    return () => el.removeEventListener('wheel', onWheel)
  }, [ref])

  const ticks = timeTicks(start, end, Math.max(2, Math.floor(width / 120)))
  const formatTick = tickFormat(start, end)
  const hoverSession = hover === null ? null : sessionAt(hover)
  const creating = drag?.kind === 'create' ? drag : null

  return (
    <div className={cn('space-y-1', className)}>
      <div className="relative h-5">
        {width > 0 && hover !== null && !drag && (
          <span
            className="absolute -translate-x-1/2 font-mono text-[10px] whitespace-nowrap text-muted-foreground tabular-nums"
            style={{ left: Math.min(width - 28, Math.max(28, sx(hover))) }}
          >
            {hoverFormat.format(new Date(hover))}
          </span>
        )}
        {creating && (
          <span
            className="absolute -translate-x-1/2 font-mono text-[10px] whitespace-nowrap text-hud tabular-nums"
            style={{ left: sx((creating.from + creating.to) / 2) }}
          >
            {formatDuration((creating.to - creating.from) / 1000)}
          </span>
        )}
        {drag?.kind === 'edge' && (
          <span
            className="absolute -translate-x-1/2 font-mono text-[10px] whitespace-nowrap text-hud tabular-nums"
            style={{ left: sx(drag.side === 'from' ? drag.from : drag.to) }}
          >
            {hoverFormat.format(new Date(drag.side === 'from' ? drag.from : drag.to))} ·{' '}
            {formatDuration((drag.to - drag.from) / 1000)}
          </span>
        )}
      </div>

      <div
        ref={ref}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerUp}
        onPointerCancel={() => setDrag(null)}
        onPointerEnter={() => (hovered.current = true)}
        onPointerLeave={() => {
          hovered.current = false
          if (!drag) setHover(null)
        }}
        className={cn(
          'group relative h-16 touch-none overflow-hidden rounded-md bg-muted/40 select-none',
          onCreate && editable ? 'cursor-crosshair' : 'cursor-pointer',
        )}
      >
        {width > 0 && (
          <>
            {trace && <TraceArea trace={trace} sx={sx} />}

            {data.map(([from, to]) => (
              <div
                key={from}
                className="absolute bottom-0.5 h-1 rounded-full bg-muted-foreground/70"
                style={{
                  left: sx(Math.max(from, start)),
                  width: Math.max(2, sx(Math.min(to, end)) - sx(Math.max(from, start))),
                }}
              />
            ))}

            {video.map(([from, to]) => (
              <div
                key={from}
                className="absolute top-0.5 h-1.5 rounded-full bg-foreground/60"
                style={{
                  left: sx(Math.max(from, start)),
                  width: Math.max(2, sx(Math.min(to, end)) - sx(Math.max(from, start))),
                }}
              />
            ))}

            {shown.map((s) => {
              const left = sx(Math.max(s.from, start))
              const w = Math.max(2, sx(Math.min(s.to, end)) - left)
              const active = (drag?.kind === 'edge' && drag.id === s.id) || pending?.id === s.id
              return (
                <div
                  key={s.id}
                  title={`${s.label} · ${formatDuration((s.to - s.from) / 1000)}`}
                  className={cn(
                    'absolute inset-y-3 overflow-hidden rounded-sm px-1.5 text-[10px] leading-5',
                    s.current
                      ? 'border border-foreground/40 bg-foreground/15 text-foreground'
                      : 'bg-muted-foreground/30 text-muted-foreground',
                    onOpen && 'hover:bg-muted-foreground/45',
                    active && 'ring-2 ring-hud',
                  )}
                  style={{ left, width: w }}
                >
                  {w > 64 && <span className="pointer-events-none block truncate">{s.label}</span>}
                  {editable && onRetime && (
                    <>
                      <Handle side="from" onPointerDown={(e) => beginEdge(e, s, 'from')} />
                      <Handle side="to" onPointerDown={(e) => beginEdge(e, s, 'to')} />
                    </>
                  )}
                </div>
              )
            })}

            {creating && (
              <div
                className="absolute inset-y-3 rounded-sm border border-dashed border-hud bg-hud/15"
                style={{ left: sx(creating.from), width: Math.max(2, sx(creating.to) - sx(creating.from)) }}
              />
            )}

            {editable &&
              onMerge &&
              !drag &&
              shown.slice(1).map((b, i) => {
                const a = shown[i]
                const mid = (sx(a.to) + sx(b.from)) / 2
                if (mid < 0 || mid > width) return null
                return (
                  <button
                    key={`${a.id}:${b.id}`}
                    type="button"
                    aria-label={`Merge ${a.label} and ${b.label}`}
                    title="Merge these sessions"
                    onPointerDown={(e) => e.stopPropagation()}
                    onClick={() => void onMerge(a.id, b.id)}
                    className="absolute top-1/2 z-10 flex size-6 -translate-1/2 items-center justify-center rounded-full border bg-panel-raised text-muted-foreground opacity-0 shadow-xs transition-opacity group-hover:opacity-100 hover:text-foreground focus-visible:opacity-100 focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
                    style={{ left: mid }}
                  >
                    <Combine className="size-3.5" />
                  </button>
                )
              })}

            {hover !== null && !drag && (
              <div
                className={cn(
                  'pointer-events-none absolute inset-y-0 w-px',
                  editable && onSplit && hoverSession ? 'bg-foreground/70' : 'bg-foreground/30',
                )}
                style={{ left: sx(hover) }}
              />
            )}

            {cursor !== undefined && cursor >= start && cursor <= end && (
              <div
                className="pointer-events-none absolute inset-y-0 w-0.5 -translate-x-1/2 bg-hud"
                style={{ left: sx(cursor) }}
              />
            )}
          </>
        )}
      </div>

      <div className="relative h-4">
        {width > 0 &&
          ticks.map((t) => (
            <span
              key={t}
              className="absolute -translate-x-1/2 font-mono text-[10px] whitespace-nowrap text-subtle-foreground tabular-nums"
              style={{ left: sx(t) }}
            >
              {formatTick(t)}
            </span>
          ))}
      </div>
    </div>
  )
}

function Handle({ side, onPointerDown }: { side: 'from' | 'to'; onPointerDown: (e: ReactPointerEvent) => void }) {
  return (
    <div
      onPointerDown={onPointerDown}
      className={cn(
        'absolute inset-y-0 z-10 flex w-2.5 cursor-ew-resize items-center justify-center',
        side === 'from' ? 'left-0' : 'right-0',
      )}
    >
      <span className="h-5 w-1 rounded-full bg-foreground/50 opacity-0 transition-opacity group-hover:opacity-100" />
    </div>
  )
}

function TraceArea({ trace, sx }: { trace: TrackTrace; sx: (v: number) => number }) {
  if (trace.max <= 0) return null
  let path = ''
  let open = false
  let lastX = 0
  trace.x.forEach((x, i) => {
    const v = trace.y[i]
    if (v === null) {
      if (open) path += `L${lastX},64Z`
      open = false
      return
    }
    const px = sx(x)
    const py = 64 - Math.min(1, v / trace.max) * 44
    path += open ? `L${px},${py}` : `M${px},64L${px},${py}`
    open = true
    lastX = px
  })
  if (open) path += `L${lastX},64Z`
  return (
    <svg className="pointer-events-none absolute inset-0 size-full" preserveAspectRatio="none">
      <path d={path} className="fill-foreground/10" />
    </svg>
  )
}
