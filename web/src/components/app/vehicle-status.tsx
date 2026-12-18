import { CircleCheck, CircleDashed, TriangleAlert, type LucideIcon } from 'lucide-react'
import type { Vehicle } from '@/lib/core'
import { formatDate } from '@/lib/format'
import { cn } from '@/lib/utils'
import type { NodeHealth } from '@/mocks/live'

export function VehicleStatus({ vehicle, className }: { vehicle: Vehicle; className?: string }) {
  return (
    <span className={cn('inline-flex items-center gap-1.5 text-xs text-muted-foreground', className)}>
      <span
        className={cn(
          'size-1.5 rounded-full',
          vehicle.archived_at ? 'border border-subtle-foreground' : 'bg-subtle-foreground',
        )}
      />
      {vehicle.archived_at ? `Archived ${formatDate(vehicle.archived_at)}` : `Added ${formatDate(vehicle.created_at)}`}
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
