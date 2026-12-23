import type { ViewState } from './view'

// Insets of the plotting area, shared so everything on the time axis lines up.
export const PLOT = { left: 44, right: 10 }

export const plotWidth = (width: number) => Math.max(1, width - PLOT.left - PLOT.right)

export function scaleX(view: ViewState, width: number) {
  const [a, b] = view.view
  const k = plotWidth(width) / (b - a)
  return (x: number) => PLOT.left + (x - a) * k
}
