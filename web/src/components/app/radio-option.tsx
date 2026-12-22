import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

export function RadioOption({
  selected,
  onSelect,
  children,
}: {
  selected: boolean
  onSelect: () => void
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
        'flex cursor-pointer gap-3 px-3 py-2.5 text-sm outline-none focus-visible:bg-panel-raised',
        selected && 'bg-panel-raised',
      )}
    >
      <span className={cn('mt-1 size-3.5 shrink-0 rounded-full border', selected && 'border-4 border-hud')} />
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  )
}
