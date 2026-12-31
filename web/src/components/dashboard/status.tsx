import { CircleCheck, LoaderCircle, OctagonAlert, TriangleAlert, type LucideIcon } from 'lucide-react'
import { cn } from '@/lib/utils'
import type { SessionRow, Severity } from './mock-data'

const severities: Record<Severity, { label: string; icon: LucideIcon; className: string }> = {
  critical: { label: 'Critical', icon: OctagonAlert, className: 'text-status-critical' },
  serious: { label: 'Serious', icon: OctagonAlert, className: 'text-status-serious' },
  warning: { label: 'Warning', icon: TriangleAlert, className: 'text-status-warning' },
  good: { label: 'Resolved', icon: CircleCheck, className: 'text-status-good' },
}

export function StatusIcon({ severity, className }: { severity: Severity; className?: string }) {
  const { icon: Icon, className: color, label } = severities[severity]
  return <Icon aria-label={label} className={cn('size-4 shrink-0', color, className)} />
}

export function StatusLabel({ severity }: { severity: Severity }) {
  return <span className="text-xs font-medium text-foreground">{severities[severity].label}</span>
}

export function LiveDot({ className }: { className?: string }) {
  return (
    <span className={cn('relative flex size-2 shrink-0', className)}>
      <span className="absolute inline-flex size-full animate-ping rounded-full bg-status-good opacity-60" />
      <span className="relative inline-flex size-full rounded-full bg-status-good" />
    </span>
  )
}

export function SessionStatus({ status }: { status: SessionRow['status'] }) {
  if (status === 'live') {
    return (
      <span className="inline-flex items-center gap-1.5 font-mono text-[11px] font-semibold tracking-widest text-status-good uppercase">
        <LiveDot className="size-1.5" />
        Live
      </span>
    )
  }
  if (status === 'aborted') {
    return (
      <span className="inline-flex items-center gap-1.5 font-mono text-[11px] tracking-widest uppercase">
        <StatusIcon severity="warning" className="size-3.5" />
        Aborted
      </span>
    )
  }
  if (status === 'processing') {
    return (
      <span className="inline-flex items-center gap-1.5 font-mono text-[11px] tracking-widest text-muted-foreground uppercase">
        <LoaderCircle className="size-3.5 animate-spin" />
        Processing
      </span>
    )
  }
  return <span className="font-mono text-[11px] tracking-widest text-muted-foreground uppercase">Complete</span>
}
