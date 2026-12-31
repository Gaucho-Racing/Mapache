import { useQueries, useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Check, ChevronDown, MoreHorizontal, Plus, TriangleAlert, X } from 'lucide-react'
import { useState } from 'react'
import { Field, FormError } from '@/components/app/form'
import { Panel } from '@/components/hud/panel'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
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
import { Segmented } from '@/components/ui/segmented'
import { useWhileOpen } from '@/hooks/use-while-open'
import {
  canBusesQuery,
  canDatabaseQuery,
  canDatabasesQuery,
  canVersionQuery,
  currentAssignment,
  useAssignCANVersion,
  useCreateCANBus,
  useDeleteCANBus,
  useRemoveCANAssignment,
  useRenameCANBus,
  type CANAssignment,
  type CANBus,
} from '@/lib/can'
import { displayName, membersQuery, type Organization, type Vehicle } from '@/lib/core'
import { formatDate } from '@/lib/format'
import { cn } from '@/lib/utils'

const maxColumns = 3
const columnClass: Record<number, string> = { 2: 'md:grid-cols-2', 3: 'md:grid-cols-3' }

export function VehicleCANPanel({ org, vehicle, manage }: { org: Organization; vehicle: Vehicle; manage: boolean }) {
  const buses = useQuery(canBusesQuery(org.id, vehicle.id))
  const remove = useRemoveCANAssignment(org.id)
  const deleteBus = useDeleteCANBus(org.id)
  const [adding, setAdding] = useState(false)
  const [renaming, setRenaming] = useState<CANBus | null>(null)
  const [deleting, setDeleting] = useState<CANBus | null>(null)
  const [assigning, setAssigning] = useState<CANBus | null>(null)
  const [removing, setRemoving] = useState<{ bus: CANBus; assignment: CANAssignment } | null>(null)
  const editable = manage && vehicle.archived_at === null
  const list = buses.data ?? []
  const clashes = useNameClashes(org, list)
  const [selected, setSelected] = useState('')
  const shown = list.length > maxColumns ? [list.find((b) => b.id === selected) ?? list[0]] : list

  return (
    <Panel
      title="CAN buses"
      meta={buses.data && list.length > 0 ? `${list.length} ${list.length === 1 ? 'bus' : 'buses'}` : undefined}
      actions={
        editable && (
          <Button variant="outline" size="sm" onClick={() => setAdding(true)}>
            <Plus />
            Add bus
          </Button>
        )
      }
      bodyClassName="px-0 pb-0"
    >
      {buses.data && list.length === 0 && (
        <p className="px-4 pb-4 text-xs text-muted-foreground">
          Add each CAN bus on this car, then choose the DBC file its frames are read with.
        </p>
      )}
      <FormError error={buses.error ?? remove.error} className="px-4 pb-3" />
      {clashes.length > 0 && (
        <div className="mx-4 mb-3 space-y-1 rounded-lg border px-3 py-2 text-xs">
          <div className="flex items-center gap-1.5 font-medium">
            <TriangleAlert className="size-3.5 shrink-0 text-status-warning" />
            {clashes.length === 1 ? '1 signal is' : `${clashes.length} signals are`} written by more than one bus
          </div>
          <ul className="space-y-0.5 pl-5 text-muted-foreground">
            {clashes.slice(0, 5).map((c) => (
              <li key={c.name}>
                <span className="font-mono text-foreground">{c.name}</span> from {c.buses.join(' and ')}
              </li>
            ))}
            {clashes.length > 5 && <li>and {clashes.length - 5} more</li>}
          </ul>
        </div>
      )}
      {list.length > maxColumns && (
        <div className="px-4 pb-3">
          <Segmented
            label="Bus"
            value={shown[0]?.id ?? ''}
            options={list.map((b) => ({ value: b.id, label: `${b.number} · ${b.name}` }))}
            onChange={setSelected}
          />
        </div>
      )}
      {shown.length > 0 && (
        <div className={cn('grid border-t', columnClass[shown.length])}>
          {shown.map((bus, i) => (
            <BusSection
              key={bus.id}
              org={org}
              bus={bus}
              editable={editable}
              className={cn(i > 0 && 'border-t md:border-t-0 md:border-l')}
              onAssign={() => setAssigning(bus)}
              onRename={() => setRenaming(bus)}
              onDelete={() => setDeleting(bus)}
              onRemove={(assignment) => setRemoving({ bus, assignment })}
            />
          ))}
        </div>
      )}

      <BusDialog org={org} vehicle={vehicle} buses={list} open={adding} onOpenChange={setAdding} />
      <BusDialog
        org={org}
        vehicle={vehicle}
        buses={list}
        bus={renaming ?? undefined}
        open={renaming !== null}
        onOpenChange={(open) => !open && setRenaming(null)}
      />
      <AssignDialog org={org} vehicle={vehicle} bus={assigning} onOpenChange={(open) => !open && setAssigning(null)} />
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title={`Remove the ${deleting?.name} bus?`}
        description="Its CAN Database history goes with it, so frames sent on this bus number are no longer decoded. Frames and signals already stored are kept."
        action="Remove bus"
        onConfirm={() => deleteBus.mutateAsync({ vehicleID: vehicle.id, busID: deleting!.id })}
      />
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => !open && setRemoving(null)}
        title={`Remove ${removing?.assignment.database.name} v${removing?.assignment.version.number}?`}
        description="Frames from its time range are read with the version before it instead, or not at all if there is none."
        action="Remove"
        onConfirm={() =>
          remove.mutateAsync({ vehicleID: vehicle.id, busID: removing!.bus.id, id: removing!.assignment.id })
        }
      />
    </Panel>
  )
}

function useNameClashes(org: Organization, buses: CANBus[]) {
  const busesByVersion = new Map<string, { assignment: CANAssignment; buses: string[] }>()
  for (const bus of buses) {
    const a = currentAssignment(bus)
    if (!a) continue
    const entry = busesByVersion.get(a.version.id) ?? { assignment: a, buses: [] }
    entry.buses.push(bus.name)
    busesByVersion.set(a.version.id, entry)
  }
  const decoding = [...busesByVersion.values()]
  const count = decoding.reduce((n, e) => n + e.buses.length, 0)
  const versions = useQueries({
    queries: decoding.map(({ assignment: a }) => ({
      ...canVersionQuery(org.id, a.database.id, a.version.id),
      enabled: count > 1,
    })),
  })
  if (count < 2) return []
  const writers = new Map<string, string[]>()
  versions.forEach((q, i) => {
    const names = new Set(
      (q.data?.definition.messages ?? []).flatMap((m) => (m.signals ?? []).map((s) => s.mapache_signal)),
    )
    for (const name of names) writers.set(name, [...(writers.get(name) ?? []), ...decoding[i].buses])
  })
  return [...writers]
    .filter(([, owners]) => owners.length > 1)
    .map(([name, owners]) => ({ name, buses: owners }))
    .sort((a, b) => a.name.localeCompare(b.name))
}

function BusSection({
  org,
  bus,
  editable,
  className,
  onAssign,
  onRename,
  onDelete,
  onRemove,
}: {
  org: Organization
  bus: CANBus
  editable: boolean
  className?: string
  onAssign: () => void
  onRename: () => void
  onDelete: () => void
  onRemove: (a: CANAssignment) => void
}) {
  const members = useQuery(membersQuery(org.id))
  const byline = (entityID: string | null) => {
    const member = members.data?.find((m) => m.entity_id === entityID)
    return member ? displayName(member) : null
  }
  const current = currentAssignment(bus)

  return (
    <section className={cn('min-w-0', className)}>
      <div className="flex items-center gap-3 px-4 py-3">
        <span className="rounded-md border bg-panel-raised px-1.5 py-0.5 font-mono text-xs text-muted-foreground tabular-nums">
          {bus.number}
        </span>
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-medium">{bus.name}</div>
          <div className="truncate text-xs text-muted-foreground">
            {current ? (
              <>
                Read with{' '}
                <Link
                  to="/$org/can-databases/$database"
                  params={{ org: org.slug, database: current.database.id }}
                  search={{ version: current.version.id }}
                  className="text-hud hover:underline"
                >
                  {current.database.name} v{current.version.number}
                </Link>
                {current.state === 'scheduled' && ` from ${formatDate(current.effective_from)}`}
              </>
            ) : (
              <>
                No CAN Database yet
                {editable && (
                  <>
                    {' · '}
                    <button type="button" onClick={onAssign} className="text-hud hover:underline">
                      Choose one
                    </button>
                  </>
                )}
              </>
            )}
          </div>
        </div>
        {editable && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon-sm" aria-label={`More for ${bus.name}`}>
                <MoreHorizontal />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={onAssign}>
                {current ? 'Change version' : 'Choose CAN Database'}
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={onRename}>Rename</DropdownMenuItem>
              <DropdownMenuItem variant="destructive" onSelect={onDelete}>
                Remove bus
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>
      {bus.assignments.length > 0 && (
        <ul className="divide-y border-t">
          {bus.assignments.map((a) => (
            <li key={a.id} className="flex items-center gap-3 px-4 py-2.5">
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2 text-sm">
                  <Link
                    to="/$org/can-databases/$database"
                    params={{ org: org.slug, database: a.database.id }}
                    search={{ version: a.version.id }}
                    className="truncate font-medium hover:underline"
                  >
                    {a.database.name}
                  </Link>
                  <span className="font-mono text-xs text-muted-foreground">v{a.version.number}</span>
                  {a.state === 'current' && <Badge variant="outline">Current</Badge>}
                  {a.state === 'scheduled' && <Badge variant="outline">Scheduled</Badge>}
                </div>
                <div className="truncate text-xs text-muted-foreground">
                  <span className="font-mono">From {new Date(a.effective_from).toLocaleString()}</span>
                  {' · '}
                  {byline(a.created_by) ?? 'Unknown'}
                </div>
              </div>
              {editable && (
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`Remove ${a.database.name} v${a.version.number}`}
                  onClick={() => onRemove(a)}
                >
                  <X />
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function BusDialog({
  org,
  vehicle,
  buses,
  bus,
  open,
  onOpenChange,
}: {
  org: Organization
  vehicle: Vehicle
  buses: CANBus[]
  bus?: CANBus
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const shown = useWhileOpen(open, bus)
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{shown ? `Rename ${shown.name}` : 'Add a CAN bus'}</DialogTitle>
          <DialogDescription>
            {shown
              ? 'Only the name changes. Devices keep sending its frames with the same bus number.'
              : 'Devices send each frame with the number of the bus it came from.'}
          </DialogDescription>
        </DialogHeader>
        <BusForm org={org} vehicle={vehicle} buses={buses} bus={shown} onDone={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  )
}

function BusForm({
  org,
  vehicle,
  buses,
  bus,
  onDone,
}: {
  org: Organization
  vehicle: Vehicle
  buses: CANBus[]
  bus?: CANBus
  onDone: () => void
}) {
  const create = useCreateCANBus(org.id)
  const rename = useRenameCANBus(org.id)
  const taken = new Set(buses.map((b) => b.number))
  const nextFree = Array.from({ length: 256 }, (_, i) => i).find((i) => !taken.has(i)) ?? 0
  const [name, setName] = useState(bus?.name ?? (buses.length === 0 ? 'Primary' : ''))
  const [number, setNumber] = useState(String(bus?.number ?? nextFree))
  const pending = create.isPending || rename.isPending

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (bus) rename.mutate({ vehicleID: vehicle.id, busID: bus.id, name }, { onSuccess: onDone })
        else create.mutate({ vehicleID: vehicle.id, number: Number(number), name }, { onSuccess: onDone })
      }}
    >
      <Field label="Name">
        <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={50} required autoFocus />
      </Field>
      {!bus && (
        <Field label="Bus number">
          <Input
            type="number"
            min={0}
            max={255}
            value={number}
            onChange={(e) => setNumber(e.target.value)}
            required
            className="font-mono"
          />
        </Field>
      )}
      <FormError error={create.error ?? rename.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={pending || name.trim() === ''}>
          {bus ? 'Save' : 'Add bus'}
        </Button>
      </DialogFooter>
    </form>
  )
}

function AssignDialog({
  org,
  vehicle,
  bus,
  onOpenChange,
}: {
  org: Organization
  vehicle: Vehicle
  bus: CANBus | null
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={bus !== null} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Change the {bus?.name} bus’s CAN Database</DialogTitle>
          <DialogDescription>
            Frames recorded on this bus from the time you choose are read with this version. Earlier frames keep the
            version they had.
          </DialogDescription>
        </DialogHeader>
        {bus && <AssignForm org={org} vehicle={vehicle} bus={bus} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function AssignForm({
  org,
  vehicle,
  bus,
  onDone,
}: {
  org: Organization
  vehicle: Vehicle
  bus: CANBus
  onDone: () => void
}) {
  const current = currentAssignment(bus)
  const databases = useQuery(canDatabasesQuery(org.id))
  const assign = useAssignCANVersion(org.id)
  const [chosenDatabase, setDatabaseID] = useState(current?.database.id ?? '')
  const usable = (databases.data ?? []).filter((d) => d.version_count > 0)
  const databaseID = chosenDatabase || (usable.length === 1 ? usable[0].id : '')
  const detail = useQuery({ ...canDatabaseQuery(org.id, databaseID), enabled: databaseID !== '' })
  const [versionID, setVersionID] = useState('')
  const [when, setWhen] = useState<'now' | 'from'>('now')
  const [from, setFrom] = useState('')

  const database = usable.find((d) => d.id === databaseID)
  const versions = detail.data?.versions ?? []
  const version = versions.find((v) => v.id === versionID) ?? versions[0]

  if (databases.data && usable.length === 0) {
    return (
      <div className="space-y-4">
        <p className="text-sm text-muted-foreground">
          Upload a DBC file on the{' '}
          <Link to="/$org/can-databases" params={{ org: org.slug }} className="text-hud hover:underline">
            CAN Databases
          </Link>{' '}
          page first.
        </p>
        <DialogFooter>
          <Button type="button" variant="ghost" onClick={onDone}>
            Close
          </Button>
        </DialogFooter>
      </div>
    )
  }

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (!version) return
        const effectiveFrom = when === 'from' && from ? new Date(from).toISOString() : undefined
        assign.mutate(
          { vehicleID: vehicle.id, busID: bus.id, versionID: version.id, effectiveFrom },
          { onSuccess: onDone },
        )
      }}
    >
      <Field label="Database">
        <Picker
          value={database?.name}
          placeholder="Choose a database"
          options={usable.map((d) => ({ id: d.id, label: d.name }))}
          selected={databaseID}
          onSelect={(id) => {
            setDatabaseID(id)
            setVersionID('')
          }}
        />
      </Field>
      <Field label="Version">
        <Picker
          value={version && `v${version.number} · ${version.filename}`}
          placeholder={databaseID ? 'Loading versions' : 'Choose a database first'}
          options={versions.map((v, i) => ({
            id: v.id,
            label: `v${v.number} · ${v.filename}${i === 0 ? ' (latest)' : ''}`,
          }))}
          selected={version?.id ?? ''}
          onSelect={setVersionID}
          disabled={versions.length === 0}
        />
      </Field>
      <Field label="In effect from">
        <Segmented
          label="In effect from"
          value={when}
          options={[
            { value: 'now', label: 'Now' },
            { value: 'from', label: 'A specific time' },
          ]}
          onChange={setWhen}
        />
      </Field>
      {when === 'from' && (
        <Input
          type="datetime-local"
          step={1}
          value={from}
          onChange={(e) => setFrom(e.target.value)}
          required
          aria-label="In effect from"
          className="font-mono"
        />
      )}
      <FormError error={assign.error ?? databases.error ?? detail.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={!version || assign.isPending}>
          Save
        </Button>
      </DialogFooter>
    </form>
  )
}

function Picker({
  value,
  placeholder,
  options,
  selected,
  onSelect,
  disabled,
}: {
  value: string | undefined
  placeholder: string
  options: { id: string; label: string }[]
  selected: string
  onSelect: (id: string) => void
  disabled?: boolean
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild disabled={disabled}>
        <Button variant="outline" className="w-full justify-between font-normal">
          <span className={cn('truncate', !value && 'text-muted-foreground')}>{value ?? placeholder}</span>
          <ChevronDown className="text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="max-h-72 w-(--radix-dropdown-menu-trigger-width) overflow-y-auto">
        {options.map((o) => (
          <DropdownMenuItem key={o.id} onSelect={() => onSelect(o.id)}>
            <span className="flex-1 truncate">{o.label}</span>
            {o.id === selected && <Check className="stroke-3" />}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
