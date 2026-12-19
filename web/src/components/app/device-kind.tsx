import type { DeviceKind } from '@/lib/core'
import { deviceKinds } from '@/lib/device-kinds'
import { cn } from '@/lib/utils'

export function DeviceKindIcon({ kind, className }: { kind: DeviceKind; className?: string }) {
  const Icon = deviceKinds[kind].icon
  return (
    <span
      className={cn(
        'flex size-8 shrink-0 items-center justify-center rounded-lg border bg-panel-raised text-muted-foreground',
        className,
      )}
    >
      <Icon className="size-4" />
    </span>
  )
}
