import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { Check, Copy, Ellipsis, UserPlus } from 'lucide-react'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { FormError } from '@/components/app/form'
import { PersonAvatar } from '@/components/app/person-avatar'
import { Panel } from '@/components/hud/panel'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { RolePicker } from '@/components/settings/role-picker'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useAccess } from '@/hooks/use-org'
import {
  displayName,
  inviteLink,
  invitesQuery,
  meQuery,
  membersQuery,
  roleSummary,
  rolesQuery,
  useCreateInvite,
  useRemoveMember,
  useRevokeInvite,
  useSetMemberRoles,
  type CreatedInvite,
  type Member,
  type Organization,
  type Role,
} from '@/lib/core'
import { formatDate, formatRelative } from '@/lib/format'
import { useWhileOpen } from '@/hooks/use-while-open'

export function MembersPanel({ org }: { org: Organization }) {
  const { data: me } = useSuspenseQuery(meQuery)
  const access = useAccess(org.id)
  const canInvite = access.can('members.invite')
  const canManage = access.can('members.manage')
  const members = useQuery(membersQuery(org.id))
  const roles = useQuery(rolesQuery(org.id))
  const invites = useQuery({ ...invitesQuery(org.id), enabled: canInvite })
  const setRoles = useSetMemberRoles(org.id)
  const removeMember = useRemoveMember(org.id)
  const revokeInvite = useRevokeInvite(org.id)
  const [removing, setRemoving] = useState<Member | null>(null)
  const [created, setCreated] = useState<CreatedInvite | null>(null)
  const navigate = useNavigate()

  const roleList = roles.data ?? []
  const rolesOf = (member: Member) => roleList.filter((r) => member.roles.some((held) => held.id === r.id))
  const canTouch = (member: Member) => canManage && rolesOf(member).every(access.canGrant)
  const pending = invites.data?.length ?? 0

  return (
    <Panel
      id="members"
      title="Members"
      meta={members.data && `${members.data.length} members${canInvite ? ` · ${pending} pending` : ''}`}
      className="scroll-mt-20"
      bodyClassName="px-0 pb-0"
    >
      {canInvite && <InviteForm org={org} roles={roleList} canGrant={access.canGrant} onCreated={setCreated} />}
      <FormError error={members.error ?? setRoles.error ?? revokeInvite.error} className="px-4 pb-3" />
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Member</TableHead>
            <TableHead>Roles</TableHead>
            <TableHead>Joined</TableHead>
            <TableHead className="w-10" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {members.data?.map((member) => {
            const self = member.entity_id === me.entity_id
            const editable = canTouch(member)
            return (
              <TableRow key={member.entity_id}>
                <TableCell>
                  <div className="flex items-center gap-3">
                    <PersonAvatar person={member} />
                    <div className="min-w-0">
                      <div className="truncate font-medium">
                        {displayName(member)}
                        {self && <span className="font-normal text-muted-foreground"> (you)</span>}
                      </div>
                      <div className="truncate text-xs text-muted-foreground">{member.email}</div>
                    </div>
                  </div>
                </TableCell>
                <TableCell>
                  {editable ? (
                    <RolePicker
                      roles={roleList}
                      value={member.roles.map((r) => r.id)}
                      canGrant={access.canGrant}
                      disabled={setRoles.isPending}
                      onChange={(roleIDs) => setRoles.mutate({ entityID: member.entity_id, roleIDs })}
                    />
                  ) : (
                    <span className="px-2.5 text-sm">{roleSummary(member.roles)}</span>
                  )}
                </TableCell>
                <TableCell className="text-muted-foreground">{formatDate(member.joined_at)}</TableCell>
                <TableCell>
                  {(self || editable) && (
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${displayName(member)}`}>
                          <Ellipsis />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end" className="w-48">
                        <DropdownMenuItem variant="destructive" onSelect={() => setRemoving(member)}>
                          {self ? 'Leave organization' : 'Remove from organization'}
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )}
                </TableCell>
              </TableRow>
            )
          })}
          {invites.data?.map((invite) => (
            <TableRow key={invite.id}>
              <TableCell>
                <div className="flex items-center gap-3">
                  <span className="flex size-8 items-center justify-center rounded-lg border border-dashed text-muted-foreground">
                    <UserPlus className="size-3.5" />
                  </span>
                  <div className="min-w-0">
                    <div className="truncate text-muted-foreground">{invite.email}</div>
                    <div className="text-xs text-subtle-foreground">Expires {formatRelative(invite.expires_at)}</div>
                  </div>
                </div>
              </TableCell>
              <TableCell>
                <span className="px-2.5 text-sm text-muted-foreground">{roleSummary(invite.roles)}</span>
              </TableCell>
              <TableCell>
                <Badge variant="outline">Pending</Badge>
              </TableCell>
              <TableCell>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button variant="ghost" size="icon-sm" aria-label={`Actions for invite to ${invite.email}`}>
                      <Ellipsis />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end" className="w-48">
                    <DropdownMenuItem variant="destructive" onSelect={() => revokeInvite.mutate(invite.id)}>
                      Revoke invite
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => !open && setRemoving(null)}
        title={
          removing?.entity_id === me.entity_id ? `Leave ${org.name}?` : `Remove ${removing && displayName(removing)}?`
        }
        description={
          removing?.entity_id === me.entity_id
            ? "You'll lose access until someone invites you again."
            : 'They lose access to this organization immediately. You can invite them again later.'
        }
        action={removing?.entity_id === me.entity_id ? 'Leave' : 'Remove'}
        onConfirm={async () => {
          const leaving = removing!.entity_id === me.entity_id
          await removeMember.mutateAsync(removing!.entity_id)
          if (leaving) await navigate({ to: '/app' })
        }}
      />
      <InviteLinkDialog invite={created} onClose={() => setCreated(null)} />
    </Panel>
  )
}

function InviteForm({
  org,
  roles,
  canGrant,
  onCreated,
}: {
  org: Organization
  roles: Role[]
  canGrant: (role: Role) => boolean
  onCreated: (invite: CreatedInvite) => void
}) {
  const create = useCreateInvite(org.id)
  const [email, setEmail] = useState('')
  const [picked, setPicked] = useState<string[] | null>(null)
  const defaultRoles = roles.filter((r) => r.name === 'Member' && canGrant(r)).map((r) => r.id)
  const roleIDs = picked ?? defaultRoles

  return (
    <form
      className="space-y-2 px-4 pb-4"
      onSubmit={(event) => {
        event.preventDefault()
        create.mutate(
          { email, role_ids: roleIDs },
          {
            onSuccess: (invite) => {
              setEmail('')
              setPicked(null)
              onCreated(invite)
            },
          },
        )
      }}
    >
      <div className="flex flex-wrap gap-2">
        <Input
          placeholder="Email address"
          type="email"
          required
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          className="h-8 min-w-48 flex-1"
        />
        <RolePicker roles={roles} value={roleIDs} onChange={setPicked} canGrant={canGrant} variant="outline" />
        <Button size="sm" type="submit" disabled={create.isPending}>
          <UserPlus />
          Invite
        </Button>
      </div>
      <FormError error={create.error} />
    </form>
  )
}

function InviteLinkDialog({ invite: current, onClose }: { invite: CreatedInvite | null; onClose: () => void }) {
  const invite = useWhileOpen(current !== null, current)
  const [copied, setCopied] = useState(false)
  const link = invite ? inviteLink(invite.token) : ''

  return (
    <Dialog
      open={current !== null}
      onOpenChange={(open) => {
        if (!open) {
          setCopied(false)
          onClose()
        }
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Invite created</DialogTitle>
          <DialogDescription>
            Send this link to {invite?.email}. It works once, expires in 7 days, and won't be shown again.
          </DialogDescription>
        </DialogHeader>
        <div className="flex gap-2">
          <Input readOnly value={link} className="font-mono text-xs" onFocus={(e) => e.currentTarget.select()} />
          <Button
            variant="outline"
            onClick={async () => {
              await navigator.clipboard.writeText(link)
              setCopied(true)
            }}
          >
            {copied ? <Check /> : <Copy />}
            {copied ? 'Copied' : 'Copy'}
          </Button>
        </div>
        <DialogFooter>
          <Button onClick={onClose}>Done</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
