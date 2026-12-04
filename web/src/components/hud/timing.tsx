import { cn } from '@/lib/utils'
import type { TimingClass } from '@/components/dashboard/mock-data'

const timingText: Record<TimingClass, string> = {
  best: 'text-timing-best',
  personal: 'text-timing-personal',
  slower: 'text-timing-slower',
}

const timingBar: Record<TimingClass, string> = {
  best: 'bg-timing-best',
  personal: 'bg-timing-personal',
  slower: 'bg-timing-slower',
}

const timingLabel: Record<TimingClass, string> = {
  best: 'Fastest',
  personal: 'Personal best',
  slower: 'Slower',
}

export function TimingValue({
  value,
  timing,
  className,
}: {
  value: string
  timing: TimingClass | null
  className?: string
}) {
  return (
    <span
      className={cn('font-mono tabular-nums', timing ? timingText[timing] : 'text-subtle-foreground', className)}
      title={timing ? timingLabel[timing] : undefined}
    >
      {value}
    </span>
  )
}

export function TimingBar({ timing }: { timing: TimingClass | null }) {
  return <span className={cn('block h-0.5 w-full', timing ? timingBar[timing] : 'bg-muted')} />
}
