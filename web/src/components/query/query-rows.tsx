import { useQuery } from '@tanstack/react-query'
import { Code, Eye, EyeOff, Plus, Sigma, X } from 'lucide-react'
import { ExpressionInput } from '@/components/query/expression-input'
import { QueryBuilder, type DeviceOption } from '@/components/query/query-builder'
import { Button } from '@/components/ui/button'
import { catalogQuery, type QueryProblem } from '@/lib/query'
import { emptyBuilt, fromExpr, toExpr } from '@/lib/query-builder'
import { nextName, type Draft } from '@/lib/query-drafts'
import { cn } from '@/lib/utils'

export function QueryRows({
  drafts,
  setDrafts,
  signals: signalNames,
  devices,
  problem,
  onBuilderChange,
  onRun,
  onFocusQuery,
}: {
  drafts: Draft[]
  setDrafts: (f: (qs: Draft[]) => Draft[]) => void
  signals: string[]
  devices: DeviceOption[]
  problem: QueryProblem | null
  onBuilderChange: () => void
  onRun: () => void
  onFocusQuery?: (i: number) => void
}) {
  const catalog = useQuery(catalogQuery)
  const queryNames = drafts.map((q) => q.name)
  const update = (i: number, patch: Partial<Draft>) =>
    setDrafts((qs) => qs.map((q, j) => (j === i ? { ...q, ...patch } : q)))
  const toBuilder = (q: Draft) => (catalog.data ? fromExpr(q.expr, catalog.data.aggs, catalog.data.functions) : null)

  return (
    <div className="space-y-2">
      {drafts.map((q, i) => (
        <div key={q.name} className="flex items-start gap-2" onFocus={() => onFocusQuery?.(i)}>
          <span
            className={cn(
              'flex h-8 w-8 shrink-0 items-center justify-center rounded-md border font-mono text-xs',
              q.hidden ? 'text-subtle-foreground' : 'text-foreground',
            )}
          >
            {q.name}
          </span>
          <div className="min-w-0 flex-1">
            {q.built && catalog.data ? (
              <QueryBuilder
                value={q.built}
                onChange={(built) => {
                  update(i, { built, expr: toExpr(built) })
                  onBuilderChange()
                }}
                catalog={catalog.data}
                signals={signalNames}
                devices={devices}
              />
            ) : (
              <ExpressionInput
                label={`Query ${q.name}`}
                value={q.expr}
                onChange={(expr) => update(i, { expr })}
                onSubmit={onRun}
                signals={signalNames}
                functions={catalog.data?.functions ?? []}
                aggs={catalog.data?.aggs ?? []}
                queryNames={queryNames.filter((n) => n !== q.name)}
                problem={problem?.query === q.name ? problem : null}
                placeholder={q.built === null && !q.expr ? '$a * $b / 1000' : 'avg:inverter.motor_temp'}
              />
            )}
            {q.built && problem?.query === q.name && <p className="mt-1 text-xs text-destructive">{problem.message}</p>}
          </div>
          <Button
            variant="ghost"
            size="icon"
            className="size-8"
            aria-pressed={!q.built}
            aria-label={q.built ? `Edit ${q.name} as text` : `Edit ${q.name} in the builder`}
            title={
              q.built || toBuilder(q)
                ? q.built
                  ? 'Edit as text'
                  : 'Edit in the builder'
                : 'This expression uses more than the builder can show'
            }
            disabled={!q.built && !toBuilder(q)}
            onClick={() => update(i, { built: q.built ? null : toBuilder(q) })}
          >
            <Code />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            className="size-8"
            aria-label={q.hidden ? `Show ${q.name}` : `Hide ${q.name}`}
            title={q.hidden ? 'Hidden from results; other queries can still use it' : 'Hide from results'}
            onClick={() => update(i, { hidden: !q.hidden })}
          >
            {q.hidden ? <EyeOff /> : <Eye />}
          </Button>
          <Button
            variant="ghost"
            size="icon"
            className="size-8"
            aria-label={`Remove ${q.name}`}
            disabled={drafts.length === 1}
            onClick={() => setDrafts((qs) => qs.filter((_, j) => j !== i))}
          >
            <X />
          </Button>
        </div>
      ))}
      <div className="flex items-center gap-2 pt-1">
        <Button
          variant="outline"
          size="xs"
          disabled={drafts.length >= 26}
          onClick={() => setDrafts((qs) => [...qs, { name: nextName(qs), expr: '', built: emptyBuilt() }])}
        >
          <Plus />
          Add query
        </Button>
        <Button
          variant="outline"
          size="xs"
          disabled={drafts.length >= 26 || drafts.length === 0}
          onClick={() =>
            setDrafts((qs) => [
              ...qs,
              {
                name: nextName(qs),
                expr: qs
                  .map((q) => `$${q.name}`)
                  .slice(0, 2)
                  .join(' + '),
                built: null,
              },
            ])
          }
        >
          <Sigma />
          Add formula
        </Button>
      </div>
    </div>
  )
}
