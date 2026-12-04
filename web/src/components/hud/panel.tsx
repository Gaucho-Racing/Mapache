import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

type PanelProps = {
  label: string
  channel?: string
  meta?: ReactNode
  actions?: ReactNode
  framed?: boolean
  className?: string
  bodyClassName?: string
  children: ReactNode
}

export function Panel({ label, channel, meta, actions, framed, className, bodyClassName, children }: PanelProps) {
  return (
    <section className={cn('flex flex-col border bg-panel', framed && 'hud-corners', className)}>
      <header className="flex h-9 shrink-0 items-center gap-3 border-b px-3">
        <span className="size-1.5 bg-hud" aria-hidden />
        <h2 className="label-mono text-foreground">{label}</h2>
        {channel && <span className="label-mono text-subtle-foreground">{channel}</span>}
        <div className="ml-auto flex items-center gap-3">
          {meta && <span className="label-mono">{meta}</span>}
          {actions}
        </div>
      </header>
      <div className={cn('flex-1 p-4', bodyClassName)}>{children}</div>
    </section>
  )
}
