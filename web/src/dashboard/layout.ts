import { GRID_COLUMNS, type GridRect, type WidgetPlacement } from './doc'

export const MIN_SPAN = 2

const overlaps = (a: GridRect, b: GridRect) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h

export function clampRect(at: GridRect): GridRect {
  const w = Math.min(Math.max(at.w, MIN_SPAN), GRID_COLUMNS)
  return { x: Math.min(Math.max(at.x, 0), GRID_COLUMNS - w), y: Math.max(at.y, 0), w, h: Math.max(at.h, MIN_SPAN) }
}

// Pushes widgets down until none overlap, keeping `first` where it was
// dropped, then closes the gaps above them. Widgets that did not move keep
// their identity, so only the ones that changed re-render.
export function settle(widgets: WidgetPlacement[], first?: string): WidgetPlacement[] {
  const order = [...widgets].sort((a, b) =>
    a.key === first ? -1 : b.key === first ? 1 : a.at.y - b.at.y || a.at.x - b.at.x,
  )
  const placed: { key: string; at: GridRect }[] = []
  for (const w of order) {
    const at = clampRect(w.at)
    while (placed.some((p) => overlaps(p.at, at))) at.y++
    placed.push({ key: w.key, at })
  }
  placed.sort((a, b) => a.at.y - b.at.y)
  for (const p of placed) {
    while (p.at.y > 0 && !placed.some((o) => o !== p && overlaps(o.at, { ...p.at, y: p.at.y - 1 }))) p.at.y--
  }
  const settled = new Map(placed.map((p) => [p.key, p.at]))
  return widgets.map((w) => {
    const at = settled.get(w.key)!
    return at.x === w.at.x && at.y === w.at.y && at.w === w.at.w && at.h === w.at.h ? w : { ...w, at }
  })
}
