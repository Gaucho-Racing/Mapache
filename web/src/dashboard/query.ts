import { createContext, useContext, useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import type { Severity } from '@/components/dashboard/mock-data'
import { QueryPlanner } from './planner'
import type { Micros } from './view'

// Widgets describe the data they need; they never fetch. These are the
// operations the query service provides, so a source can be swapped without
// touching a widget. '*' names every signal the vehicle has.
export type CatalogQuery = { kind: 'catalog' }
export type SeriesQuery = { kind: 'series'; names: string[]; from: Micros; to: Micros; points: number }
export type LatestQuery = { kind: 'latest'; names: string[]; at: Micros }
export type LapsQuery = { kind: 'laps'; from: Micros; to: Micros }
export type EventsQuery = { kind: 'events'; from: Micros; to: Micros }
// Running time difference of every lap in the range against one of them: the
// lap starting at reference, or the fastest.
export type DeltaQuery = { kind: 'delta'; from: Micros; to: Micros; reference?: Micros }
export type Query = CatalogQuery | SeriesQuery | LatestQuery | LapsQuery | EventsQuery | DeltaQuery

export type SignalKind = 'numeric' | 'enum' | 'bool' | 'geo'

export type CatalogSignal = {
  name: string
  label: string
  kind: SignalKind
  unit: string
  decimals: number
  rate: number
  // Names for the values of an enum or bool; the signal itself is a number.
  states?: Record<number, string>
}
// Typed arrays, so nothing compares or copies them point by point. NaN is a
// real gap in the data, not an empty bucket.
export type Series = { name: string; ts: Float64Array; value: Float64Array }
// ts is the sample's own time, so readouts can show how old it is.
export type Latest = { name: string; ts: Micros | null; value: number | null }
export type Lap = { number: number; t0: Micros; t1: Micros; sectors: Micros[] }
export type EventKind = 'alert' | 'note' | 'brake' | 'corner' | 'throttle'
export type SessionEvent = {
  id: string
  kind: EventKind
  severity?: Severity
  title: string
  source: string
  t0: Micros
  t1: Micros
  lap: number | null
}
// progress is the fraction of the lap covered, at is the time since the lap
// started there, and seconds is how far behind the reference that is.
export type DeltaCurve = {
  lap: number
  t0: Micros
  t1: Micros
  progress: Float64Array
  at: Float64Array
  seconds: Float64Array
}
export type Delta = { reference: number; curves: DeltaCurve[] }

type Results = {
  catalog: CatalogSignal[]
  series: Series[]
  latest: Latest[]
  laps: Lap[]
  events: SessionEvent[]
  delta: Delta | null
}
export type Result<Q extends Query = Query> = Results[Q['kind']]

export interface QuerySource {
  run<Q extends Query>(vehicleID: string, query: Q, signal: AbortSignal): Promise<Result<Q>>
}

const PlannerContext = createContext<QueryPlanner | null>(null)
export const PlannerProvider = PlannerContext.Provider

export const MAX_POINTS = 4 * 4096
export const FRESH_MS = 5 * 60_000

// The same question always gets the same key, whatever order it was asked in.
export function normalize(query: Query): Query {
  switch (query.kind) {
    case 'catalog':
      return query
    case 'series':
      return {
        ...query,
        names: [...new Set(query.names)].sort(),
        from: Math.floor(query.from),
        to: Math.ceil(query.to),
        points: Math.min(query.points, MAX_POINTS),
      }
    case 'latest':
      return { ...query, names: [...new Set(query.names)].sort(), at: Math.floor(query.at) }
    default:
      return { ...query, from: Math.floor(query.from), to: Math.ceil(query.to) }
  }
}

export function usePlanner() {
  const planner = useContext(PlannerContext)
  if (!planner) throw new Error('usePlanner must be used inside a dashboard runtime')
  return planner
}

// data has one entry per query, in order. While pending it can be the answer
// to the previous queries, so a widget draws samples at their own times and
// looks signals up by name.
export type QueryResults = { data: (Result | undefined)[]; pending: boolean; error: Error | null }

// One query per widget rather than one per request: keeping the old answer on
// screen only works within a single observer.
export function useQueryResults(vehicleID: string, queries: Query[]): QueryResults {
  const planner = usePlanner()
  const normalized = queries.map(normalize)
  const { data, isPending, isPlaceholderData, error } = useQuery({
    queryKey: ['signals', vehicleID, normalized] as const,
    queryFn: ({ signal }) => Promise.all(normalized.map((q) => planner.load(vehicleID, q, signal))),
    placeholderData: (previous, query) => (query?.queryKey[1] === vehicleID ? previous : undefined),
    structuralSharing: false,
    staleTime: FRESH_MS,
  })
  return useMemo(
    () => ({ data: data ?? [], pending: isPending || isPlaceholderData, error }),
    [data, isPending, isPlaceholderData, error],
  )
}

const CATALOG: Query[] = [{ kind: 'catalog' }]

export function useCatalog(vehicleID: string) {
  return (useQueryResults(vehicleID, CATALOG).data[0] as CatalogSignal[] | undefined) ?? []
}
