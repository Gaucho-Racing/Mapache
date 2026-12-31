import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Cpu, Ellipsis, Plus } from 'lucide-react'
import { useState } from 'react'
import { DeviceKindIcon } from '@/components/app/device-kind'
import { FormError } from '@/components/app/form'
import { KeyDialog, type IssuedKey } from '@/components/app/key-dialog'
import { RadioCards, RadioOption } from '@/components/app/radio-option'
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import {
  devicesQuery,
  useConnectDevice,
  useDisconnectDevice,
  useRotateDeviceKey,
  vehicleDevicesQuery,
  type Connection,
  type Organization,
  type Vehicle,
} from '@/lib/core'
import { formatAgo, formatDate } from '@/lib/format'
import { lastUploadAt, orgActivityQuery } from '@/lib/ingest'
import { deviceKinds } from '@/lib/device-kinds'

export function DevicesPanel({ org, vehicle, manage }: { org: Organization; vehicle: Vehicle; manage: boolean }) {
  const connections = useQuery(vehicleDevicesQuery(org.id, vehicle.id))
  const activity = useQuery(orgActivityQuery(org.id))
  const lastUpload = (deviceID: string) =>
    lastUploadAt(activity.data?.streams ?? [], { deviceID, vehicleID: vehicle.id })
  const rotate = useRotateDeviceKey(org.id)
  const disconnect = useDisconnectDevice(org.id)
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
            Connect a device to give it a key for uploading data from {vehicle.name}.
          </p>
        </div>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Device</TableHead>
              <TableHead>Upload key</TableHead>
              <TableHead>Last upload</TableHead>
              <TableHead>Connected</TableHead>
              {manage && <TableHead className="w-10" />}
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.map((c) => (
              <TableRow
                key={c.device_id}
                className="relative cursor-pointer has-[a:focus-visible]:ring-[3px] has-[a:focus-visible]:ring-ring/50 has-[a:focus-visible]:ring-inset"
              >
                <TableCell>
                  <div className="flex items-center gap-3">
                    <DeviceKindIcon kind={c.device_kind} />
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <Link
                          to="/$org/devices/$device"
                          params={{ org: org.slug, device: c.device_id }}
                          className="font-medium outline-none after:absolute after:inset-0"
                        >
                          {c.device_name}
                        </Link>
                        {c.device_disabled_at && <Badge variant="outline">Disabled</Badge>}
                      </div>
                      <div className="text-xs text-muted-foreground">{deviceKinds[c.device_kind].label}</div>
                    </div>
                  </div>
                </TableCell>
                <TableCell className="font-mono text-xs text-muted-foreground">{c.key.id}</TableCell>
                <TableCell className="text-muted-foreground">{formatLastUpload(lastUpload(c.device_id))}</TableCell>
                <TableCell className="text-muted-foreground">{formatDate(c.created_at)}</TableCell>
                {manage && (
                  <TableCell>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          className="relative z-10"
                          aria-label={`Actions for ${c.device_name}`}
                        >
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
          const result = await rotate.mutateAsync({ vehicleID: vehicle.id, deviceID: rotating!.device_id })
          keyFor(name, result.api_key, 'New upload key')
        }}
      />
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => !open && setRemoving(null)}
        title={`Disconnect ${removing?.device_name}?`}
        description={`Its key for ${vehicle.name} stops working within 15 minutes. Data it already uploaded is kept.`}
        action="Disconnect"
        onConfirm={() => disconnect.mutateAsync({ vehicleID: vehicle.id, deviceID: removing!.device_id })}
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
      </DialogContent>
    </Dialog>
  )
}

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
  const connect = useConnectDevice(org.id)
  const available = (devices.data ?? []).filter((d) => !connected.some((c) => c.device_id === d.id))
  const [picked, setPicked] = useState<string | null>(null)
  const choice = picked ?? available[0]?.id ?? null

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        const device = available.find((d) => d.id === choice)
        if (!device) return
        connect.mutate(
          { vehicleID: vehicle.id, deviceID: device.id },
          { onSuccess: (result) => onConnected(device.name, result.api_key) },
        )
      }}
    >
      {devices.data && available.length === 0 ? (
        <div className="rounded-lg border px-4 py-6 text-center text-sm text-muted-foreground">
          {devices.data.length === 0
            ? 'This organization has no devices yet.'
            : `Every device is already connected to ${vehicle.name}.`}{' '}
          <Link
            to="/$org/devices"
            params={{ org: org.slug }}
            className="font-medium text-hud underline-offset-4 hover:underline"
          >
            Add a device
          </Link>
        </div>
      ) : (
        <RadioCards label="Device" className="max-h-80 overflow-y-auto p-0.5">
          {available.map((d) => (
            <RadioOption key={d.id} selected={choice === d.id} onSelect={() => setPicked(d.id)}>
              <div className="flex items-center gap-2">
                <span className="font-medium">{d.name}</span>
                {d.disabled_at && <Badge variant="outline">Disabled</Badge>}
              </div>
              <div className="text-xs text-muted-foreground">
                {deviceKinds[d.kind].label} ·{' '}
                {d.connections.length === 0
                  ? 'not connected to any vehicle'
                  : `connected to ${d.connections.length} other ${d.connections.length === 1 ? 'vehicle' : 'vehicles'}`}
              </div>
            </RadioOption>
          ))}
        </RadioCards>
      )}
      <FormError error={devices.error ?? connect.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={!choice || connect.isPending}>
          Connect
        </Button>
      </DialogFooter>
    </form>
  )
}

function formatLastUpload(at: string | null) {
  return at ? formatAgo(at) : 'Never'
}
