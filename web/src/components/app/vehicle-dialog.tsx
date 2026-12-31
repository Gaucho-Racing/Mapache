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
import { useWhileOpen } from '@/hooks/use-while-open'

type VehicleFields = 'all' | 'details' | 'slug'

export function VehicleDialog({
  vehicle: current,
  fields = 'all',
  open,
  onOpenChange,
  onSaved,
}: {
  vehicle?: Vehicle
  fields?: VehicleFields
  open: boolean
  onOpenChange: (open: boolean) => void
  onSaved?: (vehicle: Vehicle) => void
}) {
  const vehicle = useWhileOpen(open, current)
  const shownFields = useWhileOpen(open, fields)
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>
            {!vehicle
              ? 'Add vehicle'
              : shownFields === 'slug'
                ? `Change ${vehicle.name}'s slug`
                : `Edit ${vehicle.name}`}
          </DialogTitle>
          <DialogDescription>
            {!vehicle
              ? 'Register a car so its telemetry has somewhere to land.'
              : shownFields === 'details'
                ? 'Change how this car appears across the organization.'
                : 'Links and bookmarks that use the old slug stop working.'}
          </DialogDescription>
        </DialogHeader>
        <VehicleForm
          vehicle={vehicle}
          fields={shownFields}
          onDone={() => onOpenChange(false)}
          onSaved={(saved) => {
            onOpenChange(false)
            onSaved?.(saved)
          }}
        />
      </DialogContent>
    </Dialog>
  )
}

function VehicleForm({
  vehicle,
  fields,
  onDone,
  onSaved,
}: {
  vehicle?: Vehicle
  fields: VehicleFields
  onDone: () => void
  onSaved: (vehicle: Vehicle) => void
}) {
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
        if (vehicle) update.mutate({ id: vehicle.id, ...input }, { onSuccess: onSaved })
        else create.mutate(input, { onSuccess: onSaved })
      }}
    >
      {fields !== 'slug' && (
        <Field label="Name">
          <Input value={name} onChange={(e) => setName(e.target.value)} required autoFocus maxLength={100} />
        </Field>
      )}
      {fields !== 'details' && (
        <Field
          label="URL slug"
          hint={<SlugHint value={slugValue} fallback="Lowercase letters, numbers, and hyphens." />}
        >
          <Input
            value={slugValue}
            onChange={(e) => setSlug(e.target.value)}
            required
            autoFocus={fields === 'slug'}
            minLength={2}
            maxLength={40}
            className="font-mono"
          />
        </Field>
      )}
      {fields !== 'slug' && (
        <Field label="Description">
          <Input value={description} onChange={(e) => setDescription(e.target.value)} maxLength={500} />
        </Field>
      )}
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
