import { useQuery } from '@tanstack/react-query'
import { Ellipsis, Lock, Plus } from 'lucide-react'
import { useState } from 'react'
import { FormError } from '@/components/app/form'
import { Panel } from '@/components/hud/panel'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { RoleDialog } from '@/components/settings/role-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useAccess } from '@/hooks/use-org'
import { catalogQuery, rolesQuery, useDeleteRole, type Organization, type Role } from '@/lib/core'

export function RolesPanel({ org }: { org: Organization }) {
  const roles = useQuery(rolesQuery(org.id))
  const catalog = useQuery(catalogQuery)
  const permissionLabel = (key: string) => catalog.data?.find((p) => p.key === key)?.label ?? key
  const catalogOrder = (key: string) => {
    const i = catalog.data?.findIndex((p) => p.key === key) ?? -1
    return i === -1 ? Infinity : i
  }
  const access = useAccess(org.id)
  const remove = useDeleteRole(org.id)
  const [editing, setEditing] = useState<{ role: Role | null } | null>(null)
  const [deleting, setDeleting] = useState<Role | null>(null)
  const manage = access.can('roles.manage')

  return (
    <Panel
      id="roles"
      title="Roles"
      meta={roles.data && `${roles.data.length} roles`}
      actions={
        manage && (
          <Button variant="outline" size="xs" onClick={() => setEditing({ role: null })}>
            <Plus />
            New
          </Button>
        )
      }
      className="scroll-mt-20"
      bodyClassName="px-0 pb-0"
    >
      <p className="px-4 pb-3 text-sm text-muted-foreground">
        Roles bundle permissions. A member can hold several and gets everything they grant combined.
      </p>
      <FormError error={roles.error} className="px-4 pb-3" />
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Role</TableHead>
            <TableHead>Permissions</TableHead>
            <TableHead className="text-right">Members</TableHead>
            <TableHead className="w-10" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {roles.data?.map((role) => {
            const editable = manage && !role.system && access.canGrant(role)
            return (
              <TableRow key={role.id}>
                <TableCell className="max-w-72">
                  <div className="flex items-center gap-1.5 font-medium">
                    {role.name}
                    {role.system && <Lock className="size-3 text-muted-foreground" aria-label="Built in" />}
                  </div>
                  {role.description && <div className="truncate text-xs text-muted-foreground">{role.description}</div>}
                </TableCell>
                <TableCell>
                  <div className="flex flex-wrap gap-1">
                    {role.system ? (
                      <Badge>Everything</Badge>
                    ) : role.permissions.length ? (
                      role.permissions
                        .toSorted((a, b) => catalogOrder(a) - catalogOrder(b))
                        .map((p) => (
                          <Badge key={p} variant="outline" title={p}>
                            {permissionLabel(p)}
                          </Badge>
                        ))
                    ) : (
                      <span className="text-sm text-muted-foreground">None</span>
                    )}
                  </div>
                </TableCell>
                <TableCell className="text-right font-mono tabular-nums">{role.members}</TableCell>
                <TableCell>
                  {editable && (
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${role.name}`}>
                          <Ellipsis />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end" className="w-40">
                        <DropdownMenuItem onSelect={() => setEditing({ role })}>Edit role</DropdownMenuItem>
                        <DropdownMenuItem variant="destructive" onSelect={() => setDeleting(role)}>
                          Delete role
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )}
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
      <RoleDialog
        orgID={org.id}
        role={editing?.role ?? null}
        open={editing !== null}
        onOpenChange={(open) => !open && setEditing(null)}
      />
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title={`Delete ${deleting?.name ?? 'role'}?`}
        description={
          deleting?.members
            ? `${deleting.members} ${deleting.members === 1 ? 'member loses' : 'members lose'} this role and the permissions it grants.`
            : 'No one holds this role.'
        }
        action="Delete role"
        onConfirm={() => remove.mutateAsync(deleting!.id)}
      />
    </Panel>
  )
}
