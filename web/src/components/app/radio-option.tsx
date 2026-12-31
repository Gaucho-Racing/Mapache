import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

export function RadioCards({
  label,
  className,
  children,
}: {
  label?: string
  className?: string
  children: ReactNode
}) {
  return (
    <div role="radiogroup" aria-label={label} className={cn('grid gap-2', className)}>
      {children}
    </div>
  )
}

export function OptionCard({
  selected,
  onSelect,
  className,
  children,
}: {
  selected: boolean
  onSelect: () => void
  className?: string
  children: ReactNode
}) {
  return (
    <div
      role="radio"
      aria-checked={selected}
      tabIndex={0}
      onClick={onSelect}
      onKeyDown={(e) => {
        if (e.target === e.currentTarget && (e.key === ' ' || e.key === 'Enter')) {
          e.preventDefault()
          onSelect()
        }
      }}
      className={cn(
        'cursor-pointer rounded-lg border bg-panel text-sm transition-colors outline-none',
        'hover:border-border-strong focus-visible:ring-[3px] focus-visible:ring-ring/50',
        selected && 'border-hud bg-hud/10 ring-1 ring-hud hover:border-hud',
        className,
      )}
    >
      {children}
    </div>
  )
}

export function RadioOption(props: { selected: boolean; onSelect: () => void; children: ReactNode }) {
  return <OptionCard {...props} className="px-3.5 py-3" />
}
