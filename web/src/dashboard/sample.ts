import type { Latest, Result, Series } from './query'
import type { Micros } from './view'

// Index of the last sample at or before t, or -1.
export function indexAt(ts: Float64Array, t: number): number {
  let lo = 0
  let hi = ts.length
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if (ts[mid] <= t) lo = mid + 1
    else hi = mid
  }
  return lo - 1
}

// The last known reading at t: from the visible window when it has one,
// otherwise the last one before the window. Slow signals keep their value this
// way instead of going blank between samples.
export function readingAt(series: Series | undefined, before: Latest | undefined, t: Micros) {
  const i = series ? indexAt(series.ts, t) : -1
  if (series && i >= 0) return Number.isNaN(series.value[i]) ? null : { ts: series.ts[i], value: series.value[i] }
  if (before && before.ts !== null && before.value !== null && before.ts <= t)
    return { ts: before.ts, value: before.value }
  return null
}

// Straight-line position between samples, for things that move smoothly.
export function interpolateAt(series: Series, t: Micros): number | null {
  const i = indexAt(series.ts, t)
  if (i < 0) return null
  const a = series.value[i]
  if (i + 1 >= series.ts.length) return Number.isNaN(a) ? null : a
  const b = series.value[i + 1]
  const v = a + ((b - a) * (t - series.ts[i])) / (series.ts[i + 1] - series.ts[i] || 1)
  return Number.isNaN(v) ? null : v
}

export function indexByName<T extends { name: string }>(result: Result | undefined): Map<string, T> {
  return new Map(((result as unknown as T[] | undefined) ?? []).map((s) => [s.name, s]))
}
