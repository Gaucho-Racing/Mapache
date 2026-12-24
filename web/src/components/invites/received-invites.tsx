import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { FormError } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import { rememberOrg } from '@/hooks/use-org'
import {
  receivedInvitesQuery,
  roleSummary,
  useAcceptInvite,
  useDeclineInvite,
  type OrgRef,
  type ReceivedInvite,
} from '@/lib/core'
import { formatRelative } from '@/lib/format'

export function OrgBadge({ org }: { org: OrgRef }) {
  if (org.logo_url) return <img src={org.logo_url} alt="" className="size-9 shrink-0 rounded-lg object-cover" />
  return (
    <span className="flex size-9 shrink-0 items-center justify-center rounded-lg border bg-panel-raised text-sm font-semibold">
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
    <ul className="divide-y rounded-lg border bg-panel-raised">
      {invites.data.map((invite) => (
        <InviteRow key={invite.id} invite={invite} />
      ))}
    </ul>
  )
}

function InviteRow({ invite }: { invite: ReceivedInvite }) {
  const navigate = useNavigate()
  const accept = useAcceptInvite()
  const decline = useDeclineInvite()
  const busy = accept.isPending || decline.isPending

  return (
    <li className="space-y-3 p-3">
      <div className="flex items-center gap-3">
        <OrgBadge org={invite.org} />
        <div className="min-w-0 flex-1">
          <div className="truncate font-medium">{invite.org.name}</div>
          <div className="truncate text-xs text-muted-foreground">
            {roleSummary(invite.roles)}
            {invite.invited_by && ` · from ${invite.invited_by}`} · expires {formatRelative(invite.expires_at)}
          </div>
        </div>
      </div>
      <FormError error={accept.error ?? decline.error} />
      <div className="flex justify-end gap-2">
        <Button size="sm" variant="ghost" disabled={busy} onClick={() => decline.mutate(invite.id)}>
          Decline
        </Button>
        <Button
          size="sm"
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
          Accept
        </Button>
      </div>
    </li>
  )
}
