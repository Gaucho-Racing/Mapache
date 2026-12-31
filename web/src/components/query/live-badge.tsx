import { LoaderCircle, TriangleAlert } from 'lucide-react'
import type { ReactNode } from 'react'
import { LiveDot } from '@/components/dashboard/status'
import type { LiveStatus } from '@/lib/live-client'

const liveStates: Record<LiveStatus, { label: string; icon: ReactNode }> = {
  connecting: { label: 'Connecting', icon: <LoaderCircle className="size-3.5 animate-spin text-muted-foreground" /> },
  live: { label: 'Live', icon: <LiveDot className="size-1.5" /> },
  reconnecting: { label: 'Reconnecting', icon: <TriangleAlert className="size-3.5 text-status-warning" /> },
  failed: { label: 'Stopped', icon: <TriangleAlert className="size-3.5 text-status-critical" /> },
}

export function LiveBadge({ status, lagMs }: { status: LiveStatus; lagMs?: number }) {
  const s = liveStates[status]
  return (
    <span className="flex items-center gap-1.5 text-xs font-medium" title="Time from the device's clock to this page">
      {s.icon}
      {s.label}
      {status === 'live' && lagMs !== undefined && (
        <span className="font-mono text-[11px] font-normal text-muted-foreground tabular-nums">
          {Math.max(0, Math.round(lagMs))} ms behind
        </span>
      )}
    </span>
  )
}
