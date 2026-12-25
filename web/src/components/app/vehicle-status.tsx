import type { Vehicle } from '@/lib/core'
import { formatDate } from '@/lib/format'
import { cn } from '@/lib/utils'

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
