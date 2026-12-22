import { LiveDot } from '@/components/dashboard/status'
import { isLive, type StreamRow } from '@/lib/ingest-streams'

export function StreamStatus({ row }: { row: StreamRow }) {
  const last = row.activity?.last_at
  if (!last) return <span className="text-xs text-muted-foreground">No uploads yet</span>
  if (isLive(row)) {
    return (
      <span className="inline-flex items-center gap-1.5 text-xs font-medium text-foreground">
        <LiveDot className="size-1.5" />
        Live
      </span>
    )
  }
  return <span className="text-xs text-muted-foreground">Idle</span>
}
