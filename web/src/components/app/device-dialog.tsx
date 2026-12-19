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
import { useCreateDevice, useRenameDevice, type Device } from '@/lib/core'

export function DeviceDialog({
  orgID,
  device,
  open,
  onOpenChange,
}: {
  orgID: string
  device?: Device
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{device ? `Rename ${device.name}` : 'Add device'}</DialogTitle>
          <DialogDescription>
            {device
              ? 'Uploads it already sent stay attributed to it.'
              : 'A phone running Mapache Mobile or a logger on the car. Connect it to vehicles to give it upload keys.'}
          </DialogDescription>
        </DialogHeader>
        {open && <DeviceForm orgID={orgID} device={device} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function DeviceForm({ orgID, device, onDone }: { orgID: string; device?: Device; onDone: () => void }) {
  const create = useCreateDevice(orgID)
  const rename = useRenameDevice(orgID)
  const mutation = device ? rename : create
  const [name, setName] = useState(device?.name ?? '')

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (device) rename.mutate({ id: device.id, name }, { onSuccess: onDone })
        else create.mutate(name, { onSuccess: onDone })
      }}
    >
      <Field label="Name">
        <Input
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Pit phone"
          required
          autoFocus
          maxLength={100}
        />
      </Field>
      <FormError error={mutation.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={mutation.isPending}>
          {device ? 'Save' : 'Add device'}
        </Button>
      </DialogFooter>
    </form>
  )
}
