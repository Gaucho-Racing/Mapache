import type { QueryPlanner } from './planner'
import { MAX_POINTS, normalize, type CatalogSignal, type Series } from './query'
import { fromTime, spanEnd, toTime, type Range, type ViewState } from './view'

// One line per reading. Readings are at full rate unless the range is too long
// for one request, which `thinned` reports.
export async function selectionCsv(planner: QueryPlanner, vehicleID: string, view: ViewState, ranges: Range[]) {
  const { signal } = new AbortController()
  const catalog = (await planner.load(vehicleID, { kind: 'catalog' }, signal)) as CatalogSignal[]
  const rates = new Map(catalog.map((s) => [s.name, s.rate]))
  const lines = ['span,signal,time_us,value']
  let thinned = false
  for (const span of view.spans) {
    for (const [a, b] of ranges) {
      const end = spanEnd(span, Date.now() * 1000)
      const from = toTime(view, span, a, end) ?? (a < fromTime(view, span, span.t0) ? span.t0 : null)
      const to = toTime(view, span, b, end) ?? end
      if (from === null || to <= from) continue
      const query = normalize({ kind: 'series', names: ['*'], from, to, points: MAX_POINTS })
      for (const s of (await planner.load(vehicleID, query, signal)) as Series[]) {
        thinned ||= ((to - from) / 1_000_000) * (rates.get(s.name) ?? 0) > MAX_POINTS
        s.ts.forEach((t, i) => {
          if (!Number.isNaN(s.value[i])) lines.push(`${span.id},${s.name},${t},${s.value[i]}`)
        })
      }
    }
  }
  return { csv: lines.join('\n'), readings: lines.length - 1, thinned }
}
