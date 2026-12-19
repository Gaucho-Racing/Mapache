import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Field, FormError } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { useAccess } from '@/hooks/use-org'
import { catalogQuery, useCreateRole, useUpdateRole, type Role } from '@/lib/core'
import { useWhileOpen } from '@/hooks/use-while-open'

type RoleDialogProps = {
  orgID: string
  role: Role | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function RoleDialog(props: RoleDialogProps) {
  const role = useWhileOpen(props.open, props.role)
  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <RoleForm key={role?.id ?? 'new'} {...props} role={role} />
      </DialogContent>
    </Dialog>
  )
}

function RoleForm({ orgID, role, onOpenChange }: RoleDialogProps) {
  const catalog = useQuery(catalogQuery)
  const access = useAccess(orgID)
  const create = useCreateRole(orgID)
  const update = useUpdateRole(orgID)
  const mutation = role ? update : create
  const [name, setName] = useState(role?.name ?? '')
  const [description, setDescription] = useState(role?.description ?? '')
  const [permissions, setPermissions] = useState(role?.permissions ?? [])

  return (
    <form
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        const input = { name, description, permissions }
        const done = { onSuccess: () => onOpenChange(false) }
        if (role) update.mutate({ id: role.id, ...input }, done)
        else create.mutate(input, done)
      }}
    >
      <DialogHeader>
        <DialogTitle>{role ? 'Edit role' : 'New role'}</DialogTitle>
        <DialogDescription>
          Members get every permission from every role they hold. You can only grant permissions you have yourself.
        </DialogDescription>
      </DialogHeader>
      <Field label="Name">
        <Input value={name} onChange={(e) => setName(e.target.value)} required maxLength={50} autoFocus />
      </Field>
      <Field label="Description">
        <Input value={description} onChange={(e) => setDescription(e.target.value)} />
      </Field>
      <fieldset className="space-y-2">
        <legend className="mb-1.5 text-sm font-medium">Permissions</legend>
        <div className="divide-y rounded-lg border bg-panel-raised">
          {catalog.data?.map((p) => {
            const checked = permissions.includes(p.key)
            return (
              <label key={p.key} className="flex items-start gap-3 px-3 py-2.5 has-disabled:opacity-50">
                <Checkbox
                  className="mt-0.5"
                  checked={checked}
                  disabled={!access.can(p.key)}
                  onCheckedChange={(next) =>
                    setPermissions(next ? [...permissions, p.key] : permissions.filter((k) => k !== p.key))
                  }
                />
                <span className="grid gap-0.5">
                  <span className="font-mono text-[13px]">{p.key}</span>
                  <span className="text-xs text-muted-foreground">{p.description}</span>
                </span>
              </label>
            )
          })}
        </div>
      </fieldset>
      <FormError error={mutation.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
          Cancel
        </Button>
        <Button type="submit" disabled={mutation.isPending}>
          {role ? 'Save role' : 'Create role'}
        </Button>
      </DialogFooter>
    </form>
  )
}
