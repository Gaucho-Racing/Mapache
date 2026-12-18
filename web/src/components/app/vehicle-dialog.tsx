import { useState } from 'react'
import { Field, FormError } from '@/components/app/form'
import { SlugHint } from '@/components/app/slug-hint'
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
import { useOrg } from '@/hooks/use-org'
import { useCreateVehicle, useUpdateVehicle, type Vehicle } from '@/lib/core'
import { slugify } from '@/lib/format'

export function VehicleDialog({
  vehicle,
  open,
  onOpenChange,
}: {
  vehicle?: Vehicle
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{vehicle ? `Edit ${vehicle.name}` : 'Add vehicle'}</DialogTitle>
          <DialogDescription>
            {vehicle
              ? 'Changing the slug changes the links to this car.'
              : 'Register a car so its telemetry has somewhere to land.'}
          </DialogDescription>
        </DialogHeader>
        {open && <VehicleForm vehicle={vehicle} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function VehicleForm({ vehicle, onDone }: { vehicle?: Vehicle; onDone: () => void }) {
  const org = useOrg()
  const create = useCreateVehicle(org.id)
  const update = useUpdateVehicle(org.id)
  const mutation = vehicle ? update : create
  const [name, setName] = useState(vehicle?.name ?? '')
  const [slug, setSlug] = useState<string | null>(vehicle?.slug ?? null)
  const [description, setDescription] = useState(vehicle?.description ?? '')
  const slugValue = slug ?? slugify(name)

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        const input = { name, slug: slugify(slugValue), description }
        if (vehicle) update.mutate({ id: vehicle.id, ...input }, { onSuccess: onDone })
        else create.mutate(input, { onSuccess: onDone })
      }}
    >
      <Field label="Name">
        <Input value={name} onChange={(e) => setName(e.target.value)} required autoFocus maxLength={100} />
      </Field>
      <Field label="URL slug" hint={<SlugHint value={slugValue} fallback="Lowercase letters, numbers and hyphens." />}>
        <Input
          value={slugValue}
          onChange={(e) => setSlug(e.target.value)}
          required
          minLength={2}
          maxLength={40}
          className="font-mono"
        />
      </Field>
      <Field label="Description">
        <Input value={description} onChange={(e) => setDescription(e.target.value)} maxLength={500} />
      </Field>
      <FormError error={mutation.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={mutation.isPending}>
          {vehicle ? 'Save' : 'Add vehicle'}
        </Button>
      </DialogFooter>
    </form>
  )
}
