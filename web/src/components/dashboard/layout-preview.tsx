import { memo, type ReactNode } from 'react'
import { gridColumns, type Widget } from '@/lib/widgets'

const COL = 120
const ROW = 56
const GAP = 16
const WIDTH = gridColumns * COL + (gridColumns - 1) * GAP

type Placed = { widget: Widget; x: number; y: number; w: number; h: number }

// place mirrors the dashboard grid's sparse auto-placement: each widget takes
// the first spot at or after the previous one where it fits.
function place(widgets: Widget[]): Placed[] {
  const taken: boolean[][] = []
  const free = (r: number, c: number, w: number, h: number) => {
    if (c + w > gridColumns) return false
    for (let i = r; i < r + h; i++) for (let j = c; j < c + w; j++) if (taken[i]?.[j]) return false
    return true
  }
  const out: Placed[] = []
  let row = 0
  let col = 0
  for (const widget of widgets) {
    const w = Math.min(gridColumns, Math.max(1, widget.width))
    const h = Math.max(1, widget.height)
    while (!free(row, col, w, h)) {
      col++
      if (col + w > gridColumns) {
        col = 0
        row++
      }
    }
    for (let i = row; i < row + h; i++) {
      taken[i] ??= []
      for (let j = col; j < col + w; j++) taken[i][j] = true
    }
    out.push({ widget, x: col * (COL + GAP), y: row * (ROW + GAP), w: w * (COL + GAP) - GAP, h: h * (ROW + GAP) - GAP })
    col += w
  }
  return out
}

function seed(id: string) {
  let h = 2166136261
  for (let i = 0; i < id.length; i++) h = Math.imul(h ^ id.charCodeAt(i), 16777619)
  return () => {
    h = Math.imul(h ^ (h >>> 15), 2246822507)
    h = Math.imul(h ^ (h >>> 13), 3266489909)
    return ((h ^= h >>> 16) >>> 0) / 4294967296
  }
}

// glyph sketches what a widget kind draws, varied by the widget's ID so a
// dashboard of charts doesn't read as a row of identical tiles.
function glyph({ widget, x, y, w, h }: Placed): ReactNode {
  const rand = seed(widget.id)
  const pad = 14
  const top = h > ROW ? 34 : 12
  const ix = x + pad
  const iy = y + top
  const iw = w - pad * 2
  const ih = h - top - pad
  if (ih <= 8 || iw <= 8) return null

  switch (widget.kind) {
    case 'timeseries': {
      const lines = Math.min(2, Math.max(1, widget.queries.length))
      return Array.from({ length: lines }, (_, k) => {
        const n = 32
        const base = 0.4 + rand() * 0.2
        const [f1, f2, p1, p2] = [7 + rand() * 6, 23 + rand() * 12, rand() * 6, rand() * 6]
        const pts = Array.from({ length: n }, (_, i) => {
          const t = i / (n - 1)
          const v = base + Math.sin(t * f1 + p1 + k) * 0.22 + Math.sin(t * f2 + p2) * 0.1
          return `${(ix + t * iw).toFixed(1)},${(iy + ih * (1 - Math.min(0.95, Math.max(0.05, v)))).toFixed(1)}`
        })
        return (
          <polyline
            key={k}
            points={pts.join(' ')}
            fill="none"
            className={k === 0 ? 'stroke-series-1' : 'stroke-series-2'}
            strokeWidth={2}
            strokeLinejoin="round"
            vectorEffect="non-scaling-stroke"
          />
        )
      })
    }
    case 'map': {
      const n = 7
      const pts = Array.from({ length: n }, (_, i) => {
        const t = i / (n - 1)
        return `${ix + iw * (0.2 + 0.6 * (0.5 + Math.sin(t * 5 + rand()) * 0.5))},${iy + ih * (0.1 + 0.8 * t)}`
      })
      return (
        <>
          <polyline
            points={pts.join(' ')}
            fill="none"
            className="stroke-series-1"
            strokeWidth={2.5}
            strokeLinejoin="round"
            strokeLinecap="round"
            vectorEffect="non-scaling-stroke"
          />
          <circle cx={pts[n - 1].split(',').map(Number)[0]} cy={iy + ih * 0.9} r={7} className="fill-hud" />
        </>
      )
    }
    case 'video': {
      const cx = x + w / 2
      const cy = y + top + ih / 2
      const s = Math.min(22, ih / 3)
      return (
        <>
          <rect x={ix} y={iy} width={iw} height={ih} rx={6} className="fill-background" />
          <path
            d={`M${cx - s / 2},${cy - s / 2} L${cx + s / 2},${cy} L${cx - s / 2},${cy + s / 2} Z`}
            className="fill-muted-foreground/60"
          />
        </>
      )
    }
    case 'value': {
      const bh = Math.min(16, ih * 0.5)
      return (
        <rect
          x={ix}
          y={iy + (ih - bh) / 2}
          width={Math.min(iw, 30 + rand() * 40)}
          height={bh}
          rx={4}
          className="fill-foreground/35"
        />
      )
    }
    case 'bars': {
      const rows = Math.max(1, Math.min(4, Math.floor(ih / 24)))
      return Array.from({ length: rows }, (_, i) => (
        <rect
          key={i}
          x={ix + iw * 0.3}
          y={iy + i * (ih / rows) + ih / rows / 2 - 5}
          width={iw * 0.7 * (0.3 + rand() * 0.7)}
          height={10}
          rx={3}
          className="fill-series-1"
        />
      ))
    }
    case 'table':
    case 'note': {
      const rows = Math.max(1, Math.min(5, Math.floor(ih / 20)))
      return Array.from({ length: rows }, (_, i) => (
        <rect
          key={i}
          x={ix}
          y={iy + i * 20 + 4}
          width={iw * (widget.kind === 'note' ? 0.5 + rand() * 0.5 : 1)}
          height={6}
          rx={3}
          className="fill-muted-foreground/25"
        />
      ))
    }
  }
}

export const LayoutPreview = memo(function LayoutPreview({ widgets }: { widgets: Widget[] }) {
  const placed = place(widgets)
  const height = Math.max(...placed.map((p) => p.y + p.h), ROW)
  return (
    <svg
      viewBox={`0 0 ${WIDTH} ${Math.max(height, WIDTH * 0.5)}`}
      preserveAspectRatio="xMidYMin slice"
      className="size-full"
      aria-hidden
    >
      {placed.map((p) => (
        <g key={p.widget.id}>
          <rect x={p.x} y={p.y} width={p.w} height={p.h} rx={12} className="fill-panel stroke-border" strokeWidth={2} />
          {p.h > ROW && (
            <rect
              x={p.x + 14}
              y={p.y + 14}
              width={Math.min(p.w - 28, 70)}
              height={8}
              rx={4}
              className="fill-muted-foreground/40"
            />
          )}
          {glyph(p)}
        </g>
      ))}
    </svg>
  )
})
