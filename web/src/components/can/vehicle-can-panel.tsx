import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Check, ChevronDown, X } from 'lucide-react'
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import {
  canAssignmentsQuery,
  canDatabaseQuery,
  canDatabasesQuery,
  useAssignCANVersion,
  useRemoveCANAssignment,
  type CANAssignment,
} from '@/lib/can'
import { displayName, membersQuery, type Organization, type Vehicle } from '@/lib/core'
import { formatDate } from '@/lib/format'
import { cn } from '@/lib/utils'

export function VehicleCANPanel({ org, vehicle, manage }: { org: Organization; vehicle: Vehicle; manage: boolean }) {
  const assignments = useQuery(canAssignmentsQuery(org.id, vehicle.id))
  const members = useQuery(membersQuery(org.id))
  const remove = useRemoveCANAssignment(org.id)
  const [assigning, setAssigning] = useState(false)
  const [removing, setRemoving] = useState<CANAssignment | null>(null)
  const editable = manage && vehicle.archived_at === null
  const list = assignments.data ?? []
  const current = list.find((a) => a.state === 'current') ?? null
  const byline = (entityID: string | null) => {
    const member = members.data?.find((m) => m.entity_id === entityID)
    return member ? displayName(member) : null
  }

  return (
    <Panel
      title="CAN Database"
      meta={current ? `${current.database.name} v${current.version.number}` : undefined}
      actions={
        editable && (
          <Button variant="outline" size="sm" onClick={() => setAssigning(true)}>
            Change version
          </Button>
        )
      }
      bodyClassName="px-0 pb-0"
    >
      <p className="px-4 pb-3 text-xs text-muted-foreground">
        {current ? (
          <>
            Frames from this car are read with{' '}
            <Link
              to="/$org/can-databases/$database"
              params={{ org: org.slug, database: current.database.id }}
              search={{ version: current.version.id }}
              className="text-hud hover:underline"
            >
              {current.database.name} v{current.version.number}
            </Link>
            .
          </>
        ) : list.length > 0 ? (
          'A version is scheduled but has not taken effect yet.'
        ) : (
          'Choose the DBC file that describes this car’s CAN bus.'
        )}
      </p>
      <FormError error={assignments.error ?? remove.error} className="px-4 pb-3" />
      {list.length > 0 && (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Version</TableHead>
              <TableHead>In effect from</TableHead>
              <TableHead>Set by</TableHead>
              {editable && <TableHead className="w-10" />}
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.map((a) => {
              return (
                <TableRow key={a.id}>
                  <TableCell>
                    <Link
                      to="/$org/can-databases/$database"
                      params={{ org: org.slug, database: a.database.id }}
                      search={{ version: a.version.id }}
                      className="font-medium hover:underline"
                    >
                      {a.database.name}
                    </Link>
                    <span className="ml-2 font-mono text-xs text-muted-foreground">v{a.version.number}</span>
                    {a.state === 'current' && (
                      <Badge variant="outline" className="ml-2">
                        Current
                      </Badge>
                    )}
                    {a.state === 'scheduled' && (
                      <Badge variant="outline" className="ml-2">
                        Scheduled
                      </Badge>
                    )}
                  </TableCell>
                  <TableCell className="font-mono text-xs">{new Date(a.effective_from).toLocaleString()}</TableCell>
                  <TableCell className="text-muted-foreground">
                    {byline(a.created_by) ?? '—'}
                    <div className="text-xs">{formatDate(a.created_at)}</div>
                  </TableCell>
                  {editable && (
                    <TableCell>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={`Remove ${a.database.name} v${a.version.number}`}
                        onClick={() => setRemoving(a)}
                      >
                        <X />
                      </Button>
                    </TableCell>
                  )}
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      )}

      <AssignDialog org={org} vehicle={vehicle} current={current} open={assigning} onOpenChange={setAssigning} />
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => !open && setRemoving(null)}
        title={`Remove ${removing?.database.name} v${removing?.version.number}?`}
        description="Frames from its time range are read with the version before it instead, or not at all if there is none."
        action="Remove"
        onConfirm={() => remove.mutateAsync({ vehicleID: vehicle.id, id: removing!.id })}
      />
    </Panel>
  )
}

function AssignDialog({
  org,
  vehicle,
  current,
  open,
  onOpenChange,
}: {
  org: Organization
  vehicle: Vehicle
  current: CANAssignment | null
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Change {vehicle.name}’s CAN Database</DialogTitle>
          <DialogDescription>
            Frames recorded from the time you choose are read with this version. Earlier frames keep the version they
            had.
          </DialogDescription>
        </DialogHeader>
        {open && <AssignForm org={org} vehicle={vehicle} current={current} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function AssignForm({
  org,
  vehicle,
  current,
  onDone,
}: {
  org: Organization
  vehicle: Vehicle
  current: CANAssignment | null
  onDone: () => void
}) {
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
        assign.mutate({ vehicleID: vehicle.id, versionID: version.id, effectiveFrom }, { onSuccess: onDone })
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
