import type { HTMLAttributes, ReactNode } from 'react'
import { cn } from '@/lib/utils'

type PanelProps = {
  id?: string
  title: string
  channel?: string
  meta?: ReactNode
  actions?: ReactNode
  className?: string
  bodyClassName?: string
  headerProps?: HTMLAttributes<HTMLElement>
  children: ReactNode
}

export function Panel({
  id,
  title,
  channel,
  meta,
  actions,
  className,
  bodyClassName,
  headerProps,
  children,
}: PanelProps) {
  return (
    <section id={id} className={cn('flex flex-col overflow-hidden rounded-xl border bg-panel shadow-xs', className)}>
      <header {...headerProps} className={cn('flex h-11 shrink-0 items-center gap-2.5 px-4', headerProps?.className)}>
        <h2 className="min-w-0 truncate text-sm font-semibold" title={title}>
          {title}
        </h2>
        {channel && <span className="font-mono text-[11px] text-subtle-foreground">{channel}</span>}
        <div className="ml-auto flex items-center gap-3">
          {meta && <span className="font-mono text-[11px] text-muted-foreground">{meta}</span>}
          {actions}
        </div>
      </header>
      <div className={cn('flex-1 px-4 pb-4', bodyClassName)}>{children}</div>
    </section>
  )
}
