import { useQuery } from '@tanstack/react-query'
import { Pencil } from 'lucide-react'
import { useId, useState } from 'react'
import { Field, FormError } from '@/components/app/form'
import { Panel } from '@/components/hud/panel'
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
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useWhileOpen } from '@/hooks/use-while-open'
import type { Organization, Vehicle } from '@/lib/core'
import { formatRelative } from '@/lib/format'
import {
  universalSignalsQuery,
  useSetMapping,
  vehicleSignalsQuery,
  type SignalInfo,
  type UniversalSignal,
} from '@/lib/signals'

export function UniversalSignalsPanel({
  org,
  vehicle,
  manage,
}: {
  org: Organization
  vehicle: Vehicle
  manage: boolean
}) {
  const universal = useQuery(universalSignalsQuery(org.id, vehicle.id))
  const recorded = useQuery(vehicleSignalsQuery(org.id, vehicle.id))
  const [editing, setEditing] = useState<UniversalSignal | null>(null)
  const editable = manage && vehicle.archived_at === null
  const lastReading = (source: string) => recorded.data?.find((s) => s.name === source)?.last_at

  return (
    <Panel
      title="Universal signals"
      meta={universal.data && `${universal.data.filter((u) => u.custom).length} customized`}
      bodyClassName="px-0 pb-0"
    >
      <p className="px-4 pb-3 text-xs text-muted-foreground">
        Platform features such as sessions read these, so each one points at a signal this car records.
      </p>
      <FormError error={universal.error ?? recorded.error} className="px-4 pb-3" />
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Signal</TableHead>
            <TableHead>Reads from</TableHead>
            <TableHead>Last reading</TableHead>
            {editable && <TableHead className="w-10" />}
          </TableRow>
        </TableHeader>
        <TableBody>
          {universal.data?.map((u) => {
            const last = lastReading(u.source)
            return (
              <TableRow key={u.name}>
                <TableCell>
                  <div className="font-medium">
                    {u.label} <span className="text-xs font-normal text-muted-foreground">{u.unit}</span>
                  </div>
                  <div className="font-mono text-xs text-muted-foreground">{u.name}</div>
                </TableCell>
                <TableCell>
                  <div className="flex items-center gap-2">
                    <span className="font-mono text-xs">{u.source}</span>
                    {u.custom && <Badge variant="outline">Custom</Badge>}
                  </div>
                  {(u.scale !== 1 || u.offset !== 0) && (
                    <div className="font-mono text-xs text-muted-foreground">{transform(u)}</div>
                  )}
                </TableCell>
                <TableCell className="text-muted-foreground">
                  {recorded.data ? (last ? formatRelative(last) : 'No readings yet') : '—'}
                </TableCell>
                {editable && (
                  <TableCell>
                    <Button variant="ghost" size="icon" aria-label={`Edit ${u.label}`} onClick={() => setEditing(u)}>
                      <Pencil />
                    </Button>
                  </TableCell>
                )}
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
      <MappingDialog
        org={org}
        vehicle={vehicle}
        signal={editing}
        recorded={recorded.data ?? []}
        onOpenChange={(open) => !open && setEditing(null)}
      />
    </Panel>
  )
}

function transform(u: Pick<UniversalSignal, 'scale' | 'offset'>) {
  const parts = ['value']
  if (u.scale !== 1) parts.push(`× ${u.scale}`)
  if (u.offset !== 0) parts.push(u.offset > 0 ? `+ ${u.offset}` : `− ${Math.abs(u.offset)}`)
  return parts.join(' ')
}

function MappingDialog({
  org,
  vehicle,
  signal: current,
  recorded,
  onOpenChange,
}: {
  org: Organization
  vehicle: Vehicle
  signal: UniversalSignal | null
  recorded: SignalInfo[]
  onOpenChange: (open: boolean) => void
}) {
  const open = current !== null
  const signal = useWhileOpen(open, current)
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        {signal && (
          <>
            <DialogHeader>
              <DialogTitle>Edit {signal.label.toLowerCase()}</DialogTitle>
              <DialogDescription>
                Choose the signal {vehicle.name} records for {signal.label.toLowerCase()}. By default it reads{' '}
                <span className="font-mono">{signal.default}</span>.
              </DialogDescription>
            </DialogHeader>
            <MappingForm
              key={signal.name}
              org={org}
              vehicle={vehicle}
              signal={signal}
              recorded={recorded}
              onDone={() => onOpenChange(false)}
            />
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}

function MappingForm({
  org,
  vehicle,
  signal,
  recorded,
  onDone,
}: {
  org: Organization
  vehicle: Vehicle
  signal: UniversalSignal
  recorded: SignalInfo[]
  onDone: () => void
}) {
  const save = useSetMapping(org.id, vehicle.id)
  const listId = useId()
  const [source, setSource] = useState(signal.source)
  const [scale, setScale] = useState(String(signal.scale))
  const [offset, setOffset] = useState(String(signal.offset))
  const preview = { scale: Number(scale) || 1, offset: Number(offset) || 0 }

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate(
          { name: signal.name, input: { source: source.trim(), scale: Number(scale), offset: Number(offset) } },
          { onSuccess: onDone },
        )
      }}
    >
      <Field label="Source signal" hint="Any signal name; suggestions are signals this car has recorded.">
        <Input
          value={source}
          onChange={(e) => setSource(e.target.value)}
          list={listId}
          required
          autoFocus
          maxLength={128}
          className="font-mono"
        />
        <datalist id={listId}>
          {recorded.map((s) => (
            <option key={s.name} value={s.name} />
          ))}
        </datalist>
      </Field>
      <div className="grid grid-cols-2 gap-3">
        <Field label="Scale">
          <Input type="number" step="any" value={scale} onChange={(e) => setScale(e.target.value)} required />
        </Field>
        <Field label="Offset">
          <Input type="number" step="any" value={offset} onChange={(e) => setOffset(e.target.value)} required />
        </Field>
      </div>
      <p className="text-xs text-muted-foreground">
        Reads as <span className="font-mono">{transform(preview)}</span>, in {signal.unit}.
      </p>
      <FormError error={save.error} />
      <DialogFooter>
        {signal.custom && (
          <Button
            type="button"
            variant="outline"
            className="sm:mr-auto"
            disabled={save.isPending}
            onClick={() => save.mutate({ name: signal.name, input: null }, { onSuccess: onDone })}
          >
            Reset to default
          </Button>
        )}
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={save.isPending}>
          Save
        </Button>
      </DialogFooter>
    </form>
  )
}
