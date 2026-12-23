import { GRID_COLUMNS, MAX_HEIGHT, type GridRect, type WidgetPlacement } from './doc'

export const MIN_SPAN = 2

const sharesColumns = (a: GridRect, b: GridRect) => a.x < b.x + b.w && b.x < a.x + a.w
const overlaps = (a: GridRect, b: GridRect) => sharesColumns(a, b) && a.y < b.y + b.h && b.y < a.y + a.h

export function clampRect(at: GridRect): GridRect {
  const w = Math.min(Math.max(at.w, MIN_SPAN), GRID_COLUMNS)
  return {
    x: Math.min(Math.max(at.x, 0), GRID_COLUMNS - w),
    y: Math.max(at.y, 0),
    w,
    h: Math.min(Math.max(at.h, MIN_SPAN), MAX_HEIGHT),
  }
}

// Pushes widgets down until none overlap, keeping `first` where it was
// dropped, then closes the gaps above them. Widgets that did not move keep
// their identity, so only the ones that changed re-render.
export function settle(widgets: WidgetPlacement[], first?: string): WidgetPlacement[] {
  const order = [...widgets].sort((a, b) =>
    a.key === first ? -1 : b.key === first ? 1 : a.at.y - b.at.y || a.at.x - b.at.x,
  )
  const placed: { key: string; at: GridRect }[] = []
  const blocking = (at: GridRect) => placed.find((p) => overlaps(p.at, at))
  for (const w of order) {
    const at = clampRect(w.at)
    for (let hit = blocking(at); hit; hit = blocking(at)) at.y = hit.at.y + hit.at.h
    placed.push({ key: w.key, at })
  }
  placed.sort((a, b) => a.at.y - b.at.y)
  for (const p of placed) {
    const above = placed.filter((o) => o !== p && sharesColumns(o.at, p.at) && o.at.y + o.at.h <= p.at.y)
    p.at.y = Math.max(0, ...above.map((o) => o.at.y + o.at.h))
  }
  const settled = new Map(placed.map((p) => [p.key, p.at]))
  return widgets.map((w) => {
    const at = settled.get(w.key)!
    return at.x === w.at.x && at.y === w.at.y && at.w === w.at.w && at.h === w.at.h ? w : { ...w, at }
  })
}
