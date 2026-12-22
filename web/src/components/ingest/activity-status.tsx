import { LiveDot } from '@/components/dashboard/status'
import { isLive } from '@/lib/ingest'

export function ActivityStatus({ lastAt }: { lastAt: string | null }) {
  if (!lastAt) return <span className="text-xs text-muted-foreground">No uploads yet</span>
  if (isLive(lastAt)) {
    return (
      <span className="inline-flex items-center gap-1.5 text-xs font-medium text-foreground">
        <LiveDot className="size-1.5" />
        Live
      </span>
    )
  }
  return <span className="text-xs text-muted-foreground">Idle</span>
}
