import { CircleCheck, CircleDot, CircleX, GitMerge, History, MessageSquareWarning } from 'lucide-react'
import type { CANProposal } from '@/lib/can'
import { cn } from '@/lib/utils'

// ProposalStatus sums up where a proposal stands in a word or two, always as
// an icon beside its label.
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
    <span className={cn('inline-flex items-center gap-1.5 text-xs whitespace-nowrap', className)}>
      <Icon className={cn('size-3.5 shrink-0', tone)} />
      {label}
    </span>
  )
}

function describe(p: CANProposal, mergedAs: number | undefined) {
  if (p.status === 'merged') {
    return { icon: GitMerge, label: mergedAs ? `Merged as v${mergedAs}` : 'Merged', tone: 'text-muted-foreground' }
  }
  if (p.status === 'closed') return { icon: CircleX, label: 'Closed', tone: 'text-muted-foreground' }
  const c = p.checks
  if (c.mergeable) return { icon: CircleCheck, label: 'Ready to merge', tone: 'text-status-good' }
  if (c.changes_requested_by.length > 0) {
    return { icon: MessageSquareWarning, label: 'Changes requested', tone: 'text-status-serious' }
  }
  if (c.approved_by.length < c.required_approvals) {
    return {
      icon: CircleDot,
      label: `${c.approved_by.length} of ${c.required_approvals} approvals`,
      tone: 'text-status-warning',
    }
  }
  return { icon: History, label: 'Out of date', tone: 'text-status-warning' }
}
