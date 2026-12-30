import { CircleCheck, CircleDot, CircleX, GitMerge, History, MessageSquareWarning, type LucideIcon } from 'lucide-react'
import type { CANProposal } from '@/lib/can'
import { cn } from '@/lib/utils'

type Tone = 'good' | 'warning' | 'serious' | 'critical' | 'merged'

const tones: Record<Tone, { badge: string; icon: string }> = {
  good: { badge: 'bg-status-good/12 ring-status-good/35', icon: 'text-status-good' },
  warning: { badge: 'bg-status-warning/12 ring-status-warning/40', icon: 'text-status-warning' },
  serious: { badge: 'bg-status-serious/12 ring-status-serious/40', icon: 'text-status-serious' },
  critical: { badge: 'bg-status-critical/12 ring-status-critical/35', icon: 'text-status-critical' },
  merged: { badge: 'bg-hud/12 ring-hud/35', icon: 'text-hud' },
}

export function ProposalStatus({
  proposal: p,
  mergedAs,
  className,
}: {
  proposal: CANProposal
  mergedAs?: number
  className?: string
}) {
  const { icon: Icon, label, tone } = describe(p, mergedAs)
  return (
    <span
      className={cn(
        'inline-flex w-fit items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-medium whitespace-nowrap text-foreground ring-1 ring-inset',
        tones[tone].badge,
        className,
      )}
    >
      <Icon className={cn('size-3.5 shrink-0', tones[tone].icon)} />
      {label}
    </span>
  )
}

function describe(p: CANProposal, mergedAs: number | undefined): { icon: LucideIcon; label: string; tone: Tone } {
  if (p.status === 'merged')
    return { icon: GitMerge, label: mergedAs ? `Merged as v${mergedAs}` : 'Merged', tone: 'merged' }
  if (p.status === 'closed') return { icon: CircleX, label: 'Closed', tone: 'critical' }
  const c = p.checks
  if (c.mergeable) return { icon: CircleCheck, label: 'Ready to merge', tone: 'good' }
  if (c.changes_requested_by.length > 0)
    return { icon: MessageSquareWarning, label: 'Changes requested', tone: 'serious' }
  if (c.approved_by.length < c.required_approvals) {
    return { icon: CircleDot, label: `${c.approved_by.length} of ${c.required_approvals} approvals`, tone: 'warning' }
  }
  return { icon: History, label: 'Out of date', tone: 'warning' }
}
