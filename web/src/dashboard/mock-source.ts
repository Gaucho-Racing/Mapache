import { signals } from '@/mocks/signals'
import { delta, END, events, laps, START, valueOf } from './mock-session'
import type { CatalogSignal, Latest, Query, QuerySource, Result, Series } from './query'
import type { Span } from './view'

export const mockSession: Span = {
  id: 'mock-session',
  label: 'Session',
  t0: START,
  t1: END,
  offset: 0,
  origin: { producer: 'session' },
}

const byName = new Map(signals.map((s) => [s.name, s]))
const known = (names: string[]) => (names.includes('*') ? signals : names.flatMap((n) => byName.get(n) ?? []))

const catalog: CatalogSignal[] = signals.map((s) => ({
  name: s.name,
  label: s.label,
  kind: s.node === 'GPS' ? 'geo' : s.type === 'bool' ? 'bool' : s.states ? 'enum' : 'numeric',
  unit: s.unit,
  decimals: s.decimals,
  rate: s.rate,
  states: s.states,
}))

function series(names: string[], from: number, to: number, points: number): Series[] {
  const lo = Math.max(from, START)
  const hi = Math.min(to, END)
  const clocks = new Map<number, Float64Array>()
  return known(names).map(({ name, rate }) => {
    if (hi <= lo) return { name, ts: new Float64Array(), value: new Float64Array() }
    const step = Math.max((hi - lo) / Math.max(points - 1, 1), 1_000_000 / rate)
    let ts = clocks.get(step)
    if (!ts) {
      ts = Float64Array.from({ length: Math.floor((hi - lo) / step) + 1 }, (_, i) => Math.round(lo + i * step))
      clocks.set(step, ts)
    }
    return { name, ts, value: ts.map((t) => valueOf(name, t)) }
  })
}

function latest(names: string[], at: number): Latest[] {
  return known(names).map(({ name, rate }) => {
    if (at < START) return { name, ts: null, value: null }
    const interval = 1_000_000 / rate
    const ts = START + Math.floor((Math.min(at, END) - START) / interval) * interval
    return { name, ts, value: valueOf(name, ts) }
  })
}

const overlapping = <T extends { t0: number; t1: number }>(list: T[], from: number, to: number) =>
  list.filter((x) => x.t1 >= from && x.t0 <= to)

function answer(query: Query): Result {
  switch (query.kind) {
    case 'catalog':
      return catalog
    case 'series':
      return series(query.names, query.from, query.to, query.points)
    case 'latest':
      return latest(query.names, query.at)
    case 'laps':
      return overlapping(laps, query.from, query.to)
    case 'events':
      return overlapping(events(), query.from, query.to)
    case 'delta':
      return delta(overlapping(laps, query.from, query.to), query.reference)
  }
}

export const mockSource: QuerySource = {
  async run<Q extends Query>(_vehicleID: string, query: Q, signal: AbortSignal): Promise<Result<Q>> {
    signal.throwIfAborted()
    return answer(query) as Result<Q>
  },
}
