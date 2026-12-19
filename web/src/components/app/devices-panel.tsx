import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Cpu, Ellipsis, Plus } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Field, FormError } from '@/components/app/form'
import { KeyDialog, type IssuedKey } from '@/components/app/key-dialog'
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import {
  devicesQuery,
  useConnectDevice,
  useCreateDevice,
  useDisconnectDevice,
  useRotateDeviceKey,
  vehicleDevicesQuery,
  type Connection,
  type Organization,
  type Vehicle,
} from '@/lib/core'
import { formatDate, formatRelative } from '@/lib/format'
import { cn } from '@/lib/utils'

export function DevicesPanel({ org, vehicle, manage }: { org: Organization; vehicle: Vehicle; manage: boolean }) {
  const connections = useQuery(vehicleDevicesQuery(org.id, vehicle.id))
  const rotate = useRotateDeviceKey(org.id, vehicle.id)
  const disconnect = useDisconnectDevice(org.id, vehicle.id)
  const [connecting, setConnecting] = useState(false)
  const [rotating, setRotating] = useState<Connection | null>(null)
  const [removing, setRemoving] = useState<Connection | null>(null)
  const [issued, setIssued] = useState<IssuedKey | null>(null)

  const archived = vehicle.archived_at !== null
  const list = connections.data ?? []
  const keyFor = (name: string, apiKey: string, title: string) =>
    setIssued({ title, description: `Copy this key onto ${name} to upload data for ${vehicle.name}.`, apiKey })

  return (
    <Panel
      title="Devices"
      meta={connections.data && `${list.length} connected`}
      bodyClassName="px-0 pb-0"
      actions={
        manage &&
        !archived && (
          <Button variant="outline" size="sm" onClick={() => setConnecting(true)}>
            <Plus />
            Connect device
          </Button>
        )
      }
    >
      <FormError error={connections.error} className="px-4 pb-3" />
      {connections.data && list.length === 0 ? (
        <div className="flex flex-col items-center gap-2 border-t px-4 py-10 text-center">
          <Cpu className="size-5 text-muted-foreground" />
          <div className="text-sm font-medium">No devices connected</div>
          <p className="max-w-sm text-xs text-muted-foreground">
            Connect a phone or logger to give it a key for uploading data from {vehicle.name}.
          </p>
        </div>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Device</TableHead>
              <TableHead>Upload key</TableHead>
              <TableHead>Last used</TableHead>
              <TableHead>Connected</TableHead>
              {manage && <TableHead className="w-10" />}
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.map((c) => (
              <TableRow key={c.device_id}>
                <TableCell>
                  <div className="flex items-center gap-2">
                    <Link to="/$org/devices" params={{ org: org.slug }} className="font-medium hover:underline">
                      {c.device_name}
                    </Link>
                    {c.device_disabled_at && <Badge variant="outline">Disabled</Badge>}
                  </div>
                  <div className="font-mono text-[11px] text-subtle-foreground">{c.device_id}</div>
                </TableCell>
                <TableCell className="font-mono text-xs text-muted-foreground">{c.key.id}</TableCell>
                <TableCell className="text-muted-foreground">
                  {c.key.last_used_at ? formatRelative(c.key.last_used_at) : 'Never'}
                </TableCell>
                <TableCell className="text-muted-foreground">{formatDate(c.created_at)}</TableCell>
                {manage && (
                  <TableCell>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${c.device_name}`}>
                          <Ellipsis />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end" className="w-44">
                        {!archived && (
                          <DropdownMenuItem onSelect={() => setRotating(c)}>New upload key</DropdownMenuItem>
                        )}
                        <DropdownMenuItem variant="destructive" onSelect={() => setRemoving(c)}>
                          Disconnect
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </TableCell>
                )}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      <ConnectDeviceDialog
        org={org}
        vehicle={vehicle}
        connected={list}
        open={connecting}
        onOpenChange={setConnecting}
        onConnected={(name, apiKey) => keyFor(name, apiKey, `${name} connected`)}
      />
      <ConfirmDialog
        open={rotating !== null}
        onOpenChange={(open) => !open && setRotating(null)}
        title={`Replace ${rotating?.device_name}'s upload key?`}
        description="The current key stops working within 15 minutes, so update the device right away."
        action="Replace key"
        onConfirm={async () => {
          const name = rotating!.device_name
          const result = await rotate.mutateAsync(rotating!.device_id)
          keyFor(name, result.api_key, 'New upload key')
        }}
      />
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => !open && setRemoving(null)}
        title={`Disconnect ${removing?.device_name}?`}
        description={`Its key for ${vehicle.name} stops working within 15 minutes. Data it already uploaded is kept.`}
        action="Disconnect"
        onConfirm={() => disconnect.mutateAsync(removing!.device_id)}
      />
      <KeyDialog issued={issued} onClose={() => setIssued(null)} />
    </Panel>
  )
}

function ConnectDeviceDialog({
  org,
  vehicle,
  connected,
  open,
  onOpenChange,
  onConnected,
}: {
  org: Organization
  vehicle: Vehicle
  connected: Connection[]
  open: boolean
  onOpenChange: (open: boolean) => void
  onConnected: (name: string, apiKey: string) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Connect device</DialogTitle>
          <DialogDescription>
            The device gets its own key for {vehicle.name}. Its keys for other vehicles keep working.
          </DialogDescription>
        </DialogHeader>
        {open && (
          <ConnectForm
            org={org}
            vehicle={vehicle}
            connected={connected}
            onDone={() => onOpenChange(false)}
            onConnected={(name, apiKey) => {
              onOpenChange(false)
              onConnected(name, apiKey)
            }}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

const NEW = 'new'

function ConnectForm({
  org,
  vehicle,
  connected,
  onDone,
  onConnected,
}: {
  org: Organization
  vehicle: Vehicle
  connected: Connection[]
  onDone: () => void
  onConnected: (name: string, apiKey: string) => void
}) {
  const devices = useQuery(devicesQuery(org.id))
  const create = useCreateDevice(org.id)
  const connect = useConnectDevice(org.id, vehicle.id)
  const available = (devices.data ?? []).filter((d) => !connected.some((c) => c.device_id === d.id))
  const [picked, setPicked] = useState<string | null>(null)
  const [name, setName] = useState('')
  const choice = picked ?? (devices.data ? (available[0]?.id ?? NEW) : null)

  return (
    <form
      className="space-y-4"
      onSubmit={async (event) => {
        event.preventDefault()
        if (!choice) return
        try {
          const device = choice === NEW ? await create.mutateAsync(name) : available.find((d) => d.id === choice)!
          const result = await connect.mutateAsync(device.id)
          onConnected(device.name, result.api_key)
        } catch {
          // Shown by FormError from the mutation state.
        }
      }}
    >
      <div role="radiogroup" className="divide-y overflow-hidden rounded-lg border">
        {available.map((d) => (
          <Choice key={d.id} selected={choice === d.id} onSelect={() => setPicked(d.id)}>
            <div className="flex items-center gap-2">
              <span className="font-medium">{d.name}</span>
              {d.disabled_at && <Badge variant="outline">Disabled</Badge>}
            </div>
            <div className="text-xs text-muted-foreground">
              {d.connections.length === 0
                ? 'Not connected to any vehicle'
                : `Connected to ${d.connections.length} other ${d.connections.length === 1 ? 'vehicle' : 'vehicles'}`}
            </div>
          </Choice>
        ))}
        <Choice selected={choice === NEW} onSelect={() => setPicked(NEW)}>
          <div className="font-medium">New device</div>
          {choice === NEW ? (
            <Field label="Name" className="mt-2">
              <Input
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Pit phone"
                required
                autoFocus
                maxLength={100}
              />
            </Field>
          ) : (
            <div className="text-xs text-muted-foreground">Add a device to this organization and connect it</div>
          )}
        </Choice>
      </div>
      <FormError error={devices.error ?? create.error ?? connect.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={!choice || create.isPending || connect.isPending}>
          Connect
        </Button>
      </DialogFooter>
    </form>
  )
}

function Choice({ selected, onSelect, children }: { selected: boolean; onSelect: () => void; children: ReactNode }) {
  return (
    <div
      role="radio"
      aria-checked={selected}
      tabIndex={0}
      onClick={onSelect}
      onKeyDown={(e) => {
        if (e.target === e.currentTarget && (e.key === ' ' || e.key === 'Enter')) {
          e.preventDefault()
          onSelect()
        }
      }}
      className={cn(
        'flex cursor-pointer gap-3 px-3 py-2.5 text-sm outline-none focus-visible:bg-panel-raised',
        selected && 'bg-panel-raised',
      )}
    >
      <span className={cn('mt-1 size-3.5 shrink-0 rounded-full border', selected && 'border-4 border-hud')} />
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  )
}
