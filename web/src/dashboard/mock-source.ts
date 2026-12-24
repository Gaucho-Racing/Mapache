import { signals } from '@/mocks/signals'
import type { CatalogSignal, Latest, Query, QuerySource, Result, Series } from './query'
import type { Span } from './view'

// One stand-in session shared by every vehicle; mock data is never keyed by
// vehicle, since it is placeholder data until the query service exists.
const START = Date.UTC(2026, 8, 19, 17, 0, 0) * 1000
const DURATION = 1834 * 1_000_000
const END = START + DURATION

export const mockSession: Span = {
  id: 'mock-session',
  label: 'Session',
  t0: START,
  t1: END,
  offset: 0,
  origin: { producer: 'session' },
}

const byName = new Map(signals.map((s) => [s.name, s]))
const secondsAt = (ts: number) => (ts - START) / 1_000_000

function catalog(): CatalogSignal[] {
  return signals.map((s) => ({ name: s.name, unit: s.unit, rate: s.rate, first: START, last: END }))
}

function series(names: string[], from: number, to: number, points: number): Series[] {
  const lo = Math.max(from, START)
  const hi = Math.min(to, END)
  return names.flatMap((name): Series[] => {
    const signal = byName.get(name)
    if (!signal) return []
    if (hi <= lo) return [{ name, ts: [], value: [] }]
    const step = Math.max((hi - lo) / Math.max(points - 1, 1), 1_000_000 / signal.rate)
    const ts: number[] = []
    for (let t = lo; t <= hi; t += step) ts.push(Math.round(t))
    return [{ name, ts, value: ts.map((t) => signal.at(secondsAt(t))) }]
  })
}

function latest(names: string[], at: number): Latest[] {
  return names.flatMap((name): Latest[] => {
    const signal = byName.get(name)
    if (!signal) return []
    if (at < START) return [{ name, ts: null, value: null }]
    const interval = 1_000_000 / signal.rate
    const ts = START + Math.floor((Math.min(at, END) - START) / interval) * interval
    return [{ name, ts, value: signal.at(secondsAt(ts)) }]
  })
}

export const mockSource: QuerySource = {
  async run<Q extends Query>(_vehicleID: string, query: Q, signal: AbortSignal): Promise<Result<Q>> {
    signal.throwIfAborted()
    switch (query.kind) {
      case 'catalog':
        return catalog() as Result<Q>
      case 'series':
        return series(query.names, query.from, query.to, query.points) as Result<Q>
      case 'latest':
        return latest(query.names, query.at) as Result<Q>
    }
    throw new Error('unknown query kind')
  },
}
