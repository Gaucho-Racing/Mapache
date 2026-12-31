import { queryOptions } from '@tanstack/react-query'
import { request } from '@/lib/api'

export type MetricQuery = { name: string; expr: string; hidden?: boolean }

export type QueryStats = {
  elapsed_ms: number
  storage_ms: number
  rows_read: number
  bytes_read: number
  buckets: number
  step_ms: number
  statements: string[]
}

export type MetricSeries = { name: string; expr: string; values: (number | null)[] }

export type MetricsResult = {
  start_ms: number
  step_ms: number
  series: MetricSeries[]
  stats: QueryStats
  warnings: string[]
}

export type MetricsRequest = {
  queries: MetricQuery[]
  from: string
  to: string
  interval?: string
  points?: number
}

export type SQLColumn = { name: string; type: string; kind: 'time' | 'number' | 'text' | 'other' }

export type SQLResult = {
  columns: SQLColumn[]
  rows: unknown[][]
  truncated: boolean
  stats: QueryStats
  signals: string[]
}

export type CatalogFunction = { signature: string; doc: string; params: string; optional: number }

export type Catalog = {
  functions: CatalogFunction[]
  aggs: string[]
  filter_keys: string[]
  fill_modes: string[]
  tables: { name: string; doc: string }[]
}

// QueryProblem is what the engine says about a request the author can fix,
// pointing at a query and a column when it can.
export type QueryProblem = { message: string; query?: string; pos?: number }

export const vehicleQueryPath = (orgId: string, vehicleId: string) =>
  `/query/orgs/${encodeURIComponent(orgId)}/vehicles/${encodeURIComponent(vehicleId)}`

export const catalogQuery = queryOptions({
  queryKey: ['query', 'catalog'],
  queryFn: () => request<Catalog>('GET', '/query/catalog'),
  staleTime: Infinity,
})

export const metricsQuery = (orgId: string, vehicleId: string, body: MetricsRequest) =>
  queryOptions({
    queryKey: ['query', orgId, vehicleId, 'metrics', body] as const,
    queryFn: () => request<MetricsResult>('POST', `${vehicleQueryPath(orgId, vehicleId)}/metrics`, body),
    staleTime: 30_000,
    retry: false,
  })

export function problemOf(error: unknown): QueryProblem | null {
  if (!error) return null
  const body = (error as { body?: unknown }).body
  if (body && typeof body === 'object' && 'message' in body && typeof body.message === 'string') {
    return body as QueryProblem
  }
  return { message: error instanceof Error ? error.message : 'The query failed' }
}

export const toNumbers = (values: (number | null)[]) => values.map((v) => (v === null ? Number.NaN : v))
