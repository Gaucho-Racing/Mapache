import { CircleCheck, CircleDashed, TriangleAlert, type LucideIcon } from 'lucide-react'
import { LiveDot } from '@/components/dashboard/status'
import { cn } from '@/lib/utils'
import type { NodeHealth, Vehicle } from '@/mocks/vehicles'

export function VehicleStatus({ vehicle, className }: { vehicle: Vehicle; className?: string }) {
  if (vehicle.status === 'live') {
    return (
      <span className={cn('inline-flex items-center gap-1.5 text-xs font-medium text-status-good', className)}>
        <LiveDot className="size-1.5" />
        Live
      </span>
    )
  }
  return (
    <span className={cn('inline-flex items-center gap-1.5 text-xs text-muted-foreground', className)}>
      <span
        className={cn(
          'size-1.5 rounded-full',
          vehicle.status === 'idle' ? 'bg-subtle-foreground' : 'border border-subtle-foreground',
        )}
      />
      {vehicle.status === 'idle' ? `Last seen ${vehicle.lastSeen}` : 'Archived'}
    </span>
  )
}

const health: Record<NodeHealth, { label: string; icon: LucideIcon; className: string }> = {
  online: { label: 'Online', icon: CircleCheck, className: 'text-status-good' },
  degraded: { label: 'Degraded', icon: TriangleAlert, className: 'text-status-warning' },
  offline: { label: 'Offline', icon: CircleDashed, className: 'text-subtle-foreground' },
}

export function NodeHealthLabel({
  value,
  compact = false,
  className,
}: {
  value: NodeHealth
  compact?: boolean
  className?: string
}) {
  const { label, icon: Icon, className: color } = health[value]
  return (
    <span className={cn('inline-flex items-center gap-1.5 text-xs', className)} title={compact ? label : undefined}>
      <Icon className={cn('size-3.5', color)} />
      <span className={cn(compact && 'sr-only')}>{label}</span>
    </span>
  )
}
