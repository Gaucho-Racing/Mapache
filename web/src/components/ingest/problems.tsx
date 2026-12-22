import { StatusIcon } from '@/components/dashboard/status'
import { formatAgo } from '@/lib/format'
import { problemKinds, transports, type IngestProblem } from '@/lib/ingest'

const MAX_ERRORS_SHOWN = 3

export function ProblemList({
  problems,
  describe,
  empty,
}: {
  problems: IngestProblem[]
  describe?: (problem: IngestProblem) => string
  empty: string
}) {
  if (problems.length === 0) {
    return <p className="border-t px-4 py-8 text-center text-sm text-muted-foreground">{empty}</p>
  }
  return (
    <ul className="divide-y border-t">
      {problems.map((p) => {
        const kind = problemKinds[p.kind]
        return (
          <li key={`${p.at}-${p.key_id}`} className="flex gap-3 px-4 py-3">
            <StatusIcon severity={kind.severity} className="mt-0.5" />
            <div className="min-w-0 flex-1 space-y-1">
              <div className="flex items-center gap-2">
                <span className="text-sm font-medium">{kind.label}</span>
                <span className="font-mono text-[11px] text-muted-foreground">{transports[p.transport].label}</span>
                <time
                  dateTime={p.at}
                  title={new Date(p.at).toLocaleString()}
                  className="ml-auto shrink-0 font-mono text-[11px] text-subtle-foreground tabular-nums"
                >
                  {formatAgo(p.at)}
                </time>
              </div>
              {describe && <div className="truncate text-xs text-muted-foreground">{describe(p)}</div>}
              <p className="text-xs text-muted-foreground">{p.message}</p>
              {p.errors.length > 0 && (
                <ul className="space-y-0.5 rounded-md border bg-panel-raised px-2.5 py-1.5 font-mono text-[11px] text-muted-foreground">
                  {p.errors.slice(0, MAX_ERRORS_SHOWN).map((e) => (
                    <li key={e.index} className="truncate">
                      <span className="text-subtle-foreground">#{e.index}</span> {e.error}
                    </li>
                  ))}
                  {p.rejected > MAX_ERRORS_SHOWN && (
                    <li className="text-subtle-foreground">
                      {p.rejected - Math.min(p.errors.length, MAX_ERRORS_SHOWN)} more
                    </li>
                  )}
                </ul>
              )}
              {p.upload_id && <div className="font-mono text-[11px] text-subtle-foreground">{p.upload_id}</div>}
            </div>
          </li>
        )
      })}
    </ul>
  )
}
