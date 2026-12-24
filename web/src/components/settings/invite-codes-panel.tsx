import { useQuery } from '@tanstack/react-query'
import { Ellipsis, Plus, Ticket } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { toast } from 'sonner'
import { Field, FormError } from '@/components/app/form'
import { Panel } from '@/components/hud/panel'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { RolePicker } from '@/components/settings/role-picker'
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
  inviteCodeLink,
  inviteCodesQuery,
  roleSummary,
  rolesQuery,
  useCreateInviteCode,
  useRevokeInviteCode,
  type InviteCode,
  type Organization,
  type Role,
} from '@/lib/core'
import { formatRelative } from '@/lib/format'
import { cn } from '@/lib/utils'

const expiryOptions = [
  { label: '1 day', days: 1 },
  { label: '7 days', days: 7 },
  { label: '30 days', days: 30 },
  { label: 'Never', days: null },
] as const

async function copy(text: string, what: string) {
  await navigator.clipboard.writeText(text)
  toast(`${what} copied`)
}

export function InviteCodesPanel({ org }: { org: Organization }) {
  const access = useAccess(org.id)
  const canInvite = access.can('members.invite')
  const codes = useQuery({ ...inviteCodesQuery(org.id), enabled: canInvite })
  const revoke = useRevokeInviteCode(org.id)
  const [creating, setCreating] = useState(false)
  const [revoking, setRevoking] = useState<InviteCode | null>(null)

  if (!canInvite) return null

  return (
    <Panel
      id="invite-codes"
      title="Invite codes"
      meta={codes.data && `${codes.data.length} active`}
      actions={
        <Button variant="outline" size="xs" onClick={() => setCreating(true)}>
          <Plus />
          New
        </Button>
      }
      className="scroll-mt-20"
      bodyClassName="px-0 pb-0"
    >
      <p className="px-4 pb-3 text-sm text-muted-foreground">
        Anyone with a code or its link can join with the roles it grants.
      </p>
      <FormError error={codes.error ?? revoke.error} className="px-4 pb-3" />
      {codes.data?.length === 0 ? (
        <div className="flex flex-col items-center gap-2 border-t px-6 py-8 text-center">
          <Ticket className="size-5 text-muted-foreground" />
          <p className="text-sm text-muted-foreground">No active codes.</p>
        </div>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Code</TableHead>
              <TableHead>Roles</TableHead>
              <TableHead>Uses</TableHead>
              <TableHead>Expires</TableHead>
              <TableHead className="w-10" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {codes.data?.map((code) => (
              <TableRow key={code.id}>
                <TableCell>
                  <button
                    type="button"
                    className="font-mono text-sm tracking-wide hover:text-hud"
                    onClick={() => void copy(code.code, 'Code')}
                  >
                    {code.code}
                  </button>
                </TableCell>
                <TableCell className="text-sm">{roleSummary(code.roles)}</TableCell>
                <TableCell className="font-mono text-sm tabular-nums">
                  {code.uses}
                  {code.max_uses !== null && <span className="text-muted-foreground"> / {code.max_uses}</span>}
                </TableCell>
                <TableCell className="text-muted-foreground">
                  {code.expires_at ? formatRelative(code.expires_at) : 'Never'}
                </TableCell>
                <TableCell>
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button variant="ghost" size="icon-sm" aria-label={`Actions for code ${code.code}`}>
                        <Ellipsis />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end" className="w-48">
                      <DropdownMenuItem onSelect={() => void copy(code.code, 'Code')}>Copy code</DropdownMenuItem>
                      <DropdownMenuItem onSelect={() => void copy(inviteCodeLink(code.code), 'Link')}>
                        Copy link
                      </DropdownMenuItem>
                      <DropdownMenuItem variant="destructive" onSelect={() => setRevoking(code)}>
                        Revoke code
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      <CreateCodeDialog org={org} open={creating} onOpenChange={setCreating} />
      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => !open && setRevoking(null)}
        title={`Revoke ${revoking?.code}?`}
        description="The code and its link stop working immediately. Everyone who already joined keeps their access."
        action="Revoke code"
        onConfirm={async () => {
          await revoke.mutateAsync(revoking!.id)
        }}
      />
    </Panel>
  )
}

function CreateCodeDialog({
  org,
  open,
  onOpenChange,
}: {
  org: Organization
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        {open && <CreateCodeForm org={org} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function CreateCodeForm({ org, onDone }: { org: Organization; onDone: () => void }) {
  const access = useAccess(org.id)
  const roles = useQuery(rolesQuery(org.id))
  const create = useCreateInviteCode(org.id)
  const grantable = (roles.data ?? []).filter((r) => !r.system)
  const canGrant = (role: Role) => !role.system && access.canGrant(role)
  const [picked, setPicked] = useState<string[] | null>(null)
  const [expiryDays, setExpiryDays] = useState<number | null>(7)
  const [maxUses, setMaxUses] = useState('')
  const roleIDs = picked ?? grantable.filter((r) => r.name === 'Member' && canGrant(r)).map((r) => r.id)

  return (
    <form
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        create.mutate(
          {
            role_ids: roleIDs,
            expires_at: expiryDays === null ? null : new Date(Date.now() + expiryDays * 86_400_000).toISOString(),
            max_uses: maxUses.trim() === '' ? null : Number(maxUses),
          },
          {
            onSuccess: (code) => {
              void copy(code.code, 'Code')
              onDone()
            },
          },
        )
      }}
    >
      <DialogHeader>
        <DialogTitle>New invite code</DialogTitle>
        <DialogDescription>
          Anyone with the code can join {org.name}. Codes can't grant Owner, and you can revoke one at any time.
        </DialogDescription>
      </DialogHeader>
      <Group label="Roles">
        <RolePicker roles={grantable} value={roleIDs} onChange={setPicked} canGrant={canGrant} variant="outline" />
      </Group>
      <Group label="Expires after">
        <div className="grid grid-cols-4 gap-1 rounded-lg border bg-muted/40 p-1 text-sm font-medium">
          {expiryOptions.map((option) => (
            <button
              key={option.label}
              type="button"
              onClick={() => setExpiryDays(option.days)}
              className={cn(
                'h-7 rounded-md transition-colors',
                expiryDays === option.days
                  ? 'bg-background text-foreground shadow-sm'
                  : 'text-muted-foreground hover:text-foreground',
              )}
            >
              {option.label}
            </button>
          ))}
        </div>
      </Group>
      <Field label="Maximum uses" hint="Leave empty for no limit.">
        <Input
          type="number"
          inputMode="numeric"
          min={1}
          max={10000}
          value={maxUses}
          onChange={(e) => setMaxUses(e.target.value)}
          placeholder="No limit"
        />
      </Field>
      <FormError error={create.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={create.isPending}>
          Create code
        </Button>
      </DialogFooter>
    </form>
  )
}

function Group({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div role="group" aria-label={label} className="space-y-1.5">
      <div className="text-sm font-medium">{label}</div>
      {children}
    </div>
  )
}
