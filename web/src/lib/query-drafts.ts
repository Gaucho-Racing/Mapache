import type { Catalog, MetricQuery } from '@/lib/query'
import { fromExpr, type Built } from '@/lib/query-builder'

export type Draft = MetricQuery & { built?: Built | null }

const letters = 'abcdefghijklmnopqrstuvwxyz'

export function nextName(queries: MetricQuery[]) {
  const used = new Set(queries.map((q) => q.name))
  for (const l of letters) if (!used.has(l)) return l
  return `q${queries.length + 1}`
}

// resolveDraft decides, once the catalog is known, whether a query loaded as
// text can be shown in the builder.
export function resolveDraft(q: Draft, catalog: Catalog | undefined): Draft {
  return q.built === undefined && catalog ? { ...q, built: fromExpr(q.expr, catalog.aggs, catalog.functions) } : q
}

export const plainQueries = (drafts: Draft[]): MetricQuery[] =>
  drafts
    .filter((q) => q.expr.trim())
    .map(({ name, expr, hidden }) => (hidden ? { name, expr, hidden } : { name, expr }))
