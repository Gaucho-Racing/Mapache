import { createContext, useContext } from 'react'
import { keepPreviousData, useQueries } from '@tanstack/react-query'
import type { Micros } from './view'

// Widgets describe the data they need; they never fetch. These are the
// operations the query service provides, so a source can be swapped without
// touching a widget.
export type CatalogQuery = { kind: 'catalog' }
export type SeriesQuery = { kind: 'series'; names: string[]; from: Micros; to: Micros; points: number }
export type LatestQuery = { kind: 'latest'; names: string[]; at: Micros }
export type Query = CatalogQuery | SeriesQuery | LatestQuery

export type CatalogSignal = { name: string; unit: string; rate: number; first: Micros; last: Micros }
// A null value is a real gap in the data, not an empty bucket.
export type Series = { name: string; ts: Micros[]; value: (number | null)[] }
// ts is the sample's own time, so readouts can show how old it is.
export type Latest = { name: string; ts: Micros | null; value: number | null }

export type Result<Q extends Query> = Q extends CatalogQuery
  ? CatalogSignal[]
  : Q extends SeriesQuery
    ? Series[]
    : Latest[]

export interface QuerySource {
  run<Q extends Query>(vehicleID: string, query: Q, signal: AbortSignal): Promise<Result<Q>>
}

export const QuerySourceContext = createContext<QuerySource | null>(null)

export const MAX_POINTS = 4 * 4096

function normalize(query: Query): Query {
  switch (query.kind) {
    case 'catalog':
      return query
    case 'series':
      return {
        ...query,
        names: [...new Set(query.names)].sort(),
        from: Math.floor(query.from),
        to: Math.ceil(query.to),
        points: Math.min(Math.max(1, Math.round(query.points)), MAX_POINTS),
      }
    case 'latest':
      return { ...query, names: [...new Set(query.names)].sort(), at: Math.round(query.at) }
  }
}

export type QueryResults = { data: (Result<Query> | undefined)[]; pending: boolean; error: Error | null }

// Two widgets asking for the same thing share one request. Old results stay
// on screen until new ones arrive.
// shortcut: each widget swaps in its data when it lands, not all in one frame,
// and a pan refetches the whole window; fix both in a planner once real
// queries are slow enough to show it.
export function useQueryResults(vehicleID: string, queries: Query[]): QueryResults {
  const source = useContext(QuerySourceContext)
  if (!source) throw new Error('useQueryResults must be used inside a QuerySourceContext')
  return useQueries({
    queries: queries.map(normalize).map((query) => ({
      queryKey: ['signals', vehicleID, query] as const,
      queryFn: ({ signal }: { signal: AbortSignal }) => source.run(vehicleID, query, signal),
      placeholderData: keepPreviousData,
      staleTime: 30_000,
    })),
    combine: (results) => ({
      data: results.map((r) => r.data),
      pending: results.some((r) => r.isPending || r.isPlaceholderData),
      error: results.find((r) => r.error)?.error ?? null,
    }),
  })
}
