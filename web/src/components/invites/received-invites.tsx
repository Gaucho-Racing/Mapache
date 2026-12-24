import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { ArrowRight } from 'lucide-react'
import { FormError } from '@/components/app/form'
import { brandButton } from '@/components/auth/styles'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { rememberOrg } from '@/hooks/use-org'
import { receivedInvitesQuery, useAcceptInvite, useDeclineInvite, type OrgRef, type ReceivedInvite } from '@/lib/core'
import { formatRelative } from '@/lib/format'
import { cn } from '@/lib/utils'

export function OrgBadge({ org, className }: { org: OrgRef; className?: string }) {
  if (org.logo_url) {
    return <img src={org.logo_url} alt="" className={cn('size-10 shrink-0 rounded-lg object-cover', className)} />
  }
  return (
    <span
      className={cn(
        'flex size-10 shrink-0 items-center justify-center rounded-lg bg-linear-to-br from-gr-purple to-gr-pink text-base font-semibold text-white',
        className,
      )}
    >
      {org.name.charAt(0).toUpperCase()}
    </span>
  )
}

export function ReceivedInvites({ empty }: { empty?: React.ReactNode }) {
  const invites = useQuery(receivedInvitesQuery)
  if (invites.error) return <FormError error={invites.error} />
  if (!invites.data) return null
  if (invites.data.length === 0) return empty ?? null
  return (
    <ul className="space-y-3">
      {invites.data.map((invite) => (
        <InviteCard key={invite.id} invite={invite} />
      ))}
    </ul>
  )
}

function InviteCard({ invite }: { invite: ReceivedInvite }) {
  const navigate = useNavigate()
  const accept = useAcceptInvite()
  const decline = useDeclineInvite()
  const busy = accept.isPending || decline.isPending

  return (
    <li className="overflow-hidden rounded-xl border bg-panel shadow-xs">
      <div className="flex items-center gap-3 p-4">
        <OrgBadge org={invite.org} />
        <div className="min-w-0 flex-1">
          <div className="truncate font-semibold">{invite.org.name}</div>
          <div className="truncate text-sm text-muted-foreground">
            {invite.invited_by ? `Invited by ${invite.invited_by}` : 'You were invited to join'}
          </div>
        </div>
      </div>
      <dl className="grid grid-cols-[5rem_1fr] gap-x-3 gap-y-2.5 border-t px-4 py-3 text-sm">
        <dt className="text-muted-foreground">Roles</dt>
        <dd className="flex flex-wrap gap-1.5">
          {invite.roles.length ? (
            invite.roles.map((role) => (
              <Badge key={role.id} variant="outline" className="text-foreground">
                {role.name}
              </Badge>
            ))
          ) : (
            <span className="text-muted-foreground">None yet</span>
          )}
        </dd>
        <dt className="text-muted-foreground">Expires</dt>
        <dd className="tabular-nums">{formatRelative(invite.expires_at)}</dd>
      </dl>
      <div className="space-y-3 border-t p-4">
        <FormError error={accept.error ?? decline.error} />
        <div className="grid grid-cols-[auto_1fr] gap-2">
          <Button variant="outline" className="h-10" disabled={busy} onClick={() => decline.mutate(invite.id)}>
            Decline
          </Button>
          <Button
            className={brandButton}
            disabled={busy}
            onClick={() =>
              accept.mutate(invite.id, {
                onSuccess: (org) => {
                  rememberOrg(org.id)
                  void navigate({ to: '/$org', params: { org: org.slug } })
                },
              })
            }
          >
            {accept.isPending ? 'Joining…' : `Join ${invite.org.name}`} <ArrowRight />
          </Button>
        </div>
      </div>
    </li>
  )
}
