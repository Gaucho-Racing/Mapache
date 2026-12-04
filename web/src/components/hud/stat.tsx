import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

export function StatGrid({ className, children }: { className?: string; children: ReactNode }) {
  return <div className={cn('grid gap-px overflow-hidden rounded-lg border bg-border', className)}>{children}</div>
}

export function Stat({
  label,
  value,
  unit,
  hint,
  size = 'md',
}: {
  label: string
  value: string
  unit?: string
  hint?: ReactNode
  size?: 'md' | 'lg'
}) {
  return (
    <div className="bg-panel px-3 py-2.5">
      <div className="text-xs text-muted-foreground">{label}</div>
      <div className={cn('font-display font-semibold tabular-nums', size === 'lg' ? 'text-2xl' : 'text-xl')}>
        {value}
        {unit && <span className="ml-1 font-mono text-[10px] font-normal text-muted-foreground">{unit}</span>}
      </div>
      {hint && <div className="mt-0.5 font-mono text-[11px] text-subtle-foreground">{hint}</div>}
    </div>
  )
}
