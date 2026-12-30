import { useState } from 'react'
import { Field, FormError } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { useWhileOpen } from '@/hooks/use-while-open'
import { useCreateCANDatabase, useUpdateCANDatabase, type CANDatabase, type CANDatabaseDetail } from '@/lib/can'

export function CANDatabaseDialog({
  orgID,
  database: current,
  open,
  onOpenChange,
  onSaved,
}: {
  orgID: string
  database?: CANDatabase
  open: boolean
  onOpenChange: (open: boolean) => void
  onSaved?: (database: CANDatabaseDetail) => void
}) {
  const database = useWhileOpen(open, current)
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{database ? `Edit ${database.name}` : 'New CAN Database'}</DialogTitle>
          <DialogDescription>
            {database
              ? 'Change how this database appears across the organization.'
              : 'A CAN Database holds every version of one DBC file. Upload the first version next.'}
          </DialogDescription>
        </DialogHeader>
        <CANDatabaseForm
          key={database?.id ?? 'new'}
          orgID={orgID}
          database={database}
          onCancel={() => onOpenChange(false)}
          onSaved={(saved) => {
            onOpenChange(false)
            onSaved?.(saved)
          }}
        />
      </DialogContent>
    </Dialog>
  )
}

function CANDatabaseForm({
  orgID,
  database,
  onCancel,
  onSaved,
}: {
  orgID: string
  database?: CANDatabase
  onCancel: () => void
  onSaved: (database: CANDatabaseDetail) => void
}) {
  const create = useCreateCANDatabase(orgID)
  const update = useUpdateCANDatabase(orgID)
  const mutation = database ? update : create
  const [name, setName] = useState(database?.name ?? '')
  const [description, setDescription] = useState(database?.description ?? '')

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (database) update.mutate({ id: database.id, name, description }, { onSuccess: onSaved })
        else create.mutate({ name, description }, { onSuccess: onSaved })
      }}
    >
      <Field label="Name" hint="For example, the car or bus it describes.">
        <Input value={name} onChange={(e) => setName(e.target.value)} required autoFocus maxLength={100} />
      </Field>
      <Field label="Description">
        <Input value={description} onChange={(e) => setDescription(e.target.value)} maxLength={500} />
      </Field>
      <FormError error={mutation.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
        <Button type="submit" disabled={mutation.isPending}>
          {database ? 'Save' : 'Create'}
        </Button>
      </DialogFooter>
    </form>
  )
}
