import { useRef, type PointerEvent, type ReactNode } from 'react'
import { useFrame } from './store'
import { PLOT, plotWidth, scaleX } from './plot'
import { extent, type Intent, type Range, type ViewState } from './view'

type Props = {
  view: ViewState
  width: number
  height: number
  emit: (intent: Intent) => void
  children: ReactNode
}

const DRAG_PX = 4

// Everything that shares the time axis behaves the same: hover moves the
// cursor, click moves the playhead, drag zooms, shift-drag selects, and
// double-click shows everything. None of it renders React until a drag ends.
export function TimeSurface({ view, width, height, emit, children }: Props) {
  const root = useRef<HTMLDivElement>(null)
  const cursor = useRef<HTMLDivElement>(null)
  const playhead = useRef<HTMLDivElement>(null)
  const band = useRef<HTMLDivElement>(null)
  const drag = useRef<{ from: number; select: boolean; moved: boolean } | null>(null)
  const toPx = scaleX(view, width)

  useFrame((frame) => {
    const place = (el: HTMLDivElement | null, x: number | null) => {
      if (!el) return
      const visible = x !== null && x >= view.view[0] && x <= view.view[1]
      el.style.visibility = visible ? 'visible' : 'hidden'
      if (visible) el.style.transform = `translateX(${toPx(x).toFixed(1)}px)`
    }
    place(cursor.current, frame.cursor)
    place(playhead.current, frame.playhead)
  }, root)

  const xAt = (e: PointerEvent) => {
    const box = root.current!.getBoundingClientRect()
    const ratio = (e.clientX - box.left - PLOT.left) / plotWidth(width)
    return view.view[0] + Math.min(Math.max(ratio, 0), 1) * (view.view[1] - view.view[0])
  }

  const showBand = (range: Range | null) => {
    const el = band.current
    if (!el) return
    el.style.visibility = range ? 'visible' : 'hidden'
    if (!range) return
    el.style.left = `${toPx(Math.min(...range))}px`
    el.style.width = `${Math.abs(toPx(range[1]) - toPx(range[0]))}px`
  }

  const endDrag = (e: PointerEvent, commit: boolean) => {
    const d = drag.current
    drag.current = null
    showBand(null)
    if (!d || !commit) return
    const x = xAt(e)
    const range: Range = [Math.min(d.from, x), Math.max(d.from, x)]
    if (!d.moved) emit({ type: 'seek', x })
    else if (d.select) emit({ type: 'select', ranges: [range] })
    else emit({ type: 'setView', view: range })
  }

  return (
    <div ref={root} className="relative select-none" style={{ height }}>
      {children}
      <div
        ref={band}
        className="pointer-events-none invisible absolute inset-y-0 border-x border-hud bg-hud/15"
        aria-hidden
      />
      <div
        ref={playhead}
        className="pointer-events-none invisible absolute inset-y-0 left-0 w-px bg-foreground/60"
        aria-hidden
      />
      <div ref={cursor} className="pointer-events-none invisible absolute inset-y-0 left-0 w-px bg-hud" aria-hidden />
      <div
        className="absolute inset-y-0 cursor-crosshair touch-pan-y"
        style={{ left: PLOT.left, right: PLOT.right }}
        data-time-surface
        onPointerDown={(e) => {
          if (e.button !== 0) return
          e.currentTarget.setPointerCapture(e.pointerId)
          drag.current = { from: xAt(e), select: e.shiftKey, moved: false }
        }}
        onPointerMove={(e) => {
          const x = xAt(e)
          emit({ type: 'hover', x })
          const d = drag.current
          if (!d) return
          d.moved ||= Math.abs(toPx(x) - toPx(d.from)) >= DRAG_PX
          if (d.moved) showBand([d.from, x])
        }}
        onPointerUp={(e) => endDrag(e, true)}
        onPointerCancel={(e) => endDrag(e, false)}
        onPointerLeave={() => emit({ type: 'hover', x: null })}
        onDoubleClick={() => {
          emit({ type: 'select', ranges: [] })
          emit({ type: 'setView', view: extent(view, Date.now() * 1000) })
        }}
      />
    </div>
  )
}
