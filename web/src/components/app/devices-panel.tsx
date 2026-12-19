import { useQuery } from '@tanstack/react-query'
import { Check, Copy, Cpu, Ellipsis, KeyRound, Plus } from 'lucide-react'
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
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import {
  activeKeys,
  devicesQuery,
  useCreateDevice,
  useCreateDeviceKey,
  useRenameDevice,
  useRevokeDeviceKey,
  useSetDeviceDisabled,
  type Device,
  type Vehicle,
} from '@/lib/core'
import { formatDate, formatRelative } from '@/lib/format'

type Secret = { title: string; deviceName: string; apiKey: string }

export function DevicesPanel({ orgID, vehicle, manage }: { orgID: string; vehicle: Vehicle; manage: boolean }) {
  const devices = useQuery(devicesQuery(orgID, vehicle.id))
  const setDisabled = useSetDeviceDisabled(orgID, vehicle.id)
  const createKey = useCreateDeviceKey(orgID, vehicle.id)
  const [adding, setAdding] = useState(false)
  const [renaming, setRenaming] = useState<Device | null>(null)
  const [keysOf, setKeysOf] = useState<string | null>(null)
  const [disabling, setDisabling] = useState<Device | null>(null)
  const [secret, setSecret] = useState<Secret | null>(null)

  const archived = vehicle.archived_at !== null
  const list = devices.data ?? []
  const keysDevice = list.find((d) => d.id === keysOf) ?? null

  const issueKey = (device: Device) =>
    createKey.mutate(device.id, {
      onSuccess: (issued) => setSecret({ title: 'New key created', deviceName: device.name, apiKey: issued.api_key }),
    })

  return (
    <Panel
      title="Devices"
      meta={devices.data && `${list.length} ${list.length === 1 ? 'device' : 'devices'}`}
      bodyClassName="px-0 pb-0"
      actions={
        manage &&
        !archived && (
          <Button variant="outline" size="sm" onClick={() => setAdding(true)}>
            <Plus />
            Add device
          </Button>
        )
      }
    >
      <FormError error={devices.error ?? setDisabled.error ?? createKey.error} className="px-4 pb-3" />
      {devices.data && list.length === 0 ? (
        <div className="flex flex-col items-center gap-2 border-t px-4 py-10 text-center">
          <Cpu className="size-5 text-muted-foreground" />
          <div className="text-sm font-medium">No devices yet</div>
          <p className="max-w-sm text-xs text-muted-foreground">
            Add the hardware on this car, like its TCM, to give it a key for uploading data.
          </p>
        </div>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Device</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Keys</TableHead>
              <TableHead>Last used</TableHead>
              <TableHead>Added</TableHead>
              {manage && <TableHead className="w-10" />}
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.map((device) => {
              const disabled = device.disabled_at !== null
              const lastUsed = lastUsedAt(device)
              return (
                <TableRow key={device.id}>
                  <TableCell>
                    <div className="font-medium">{device.name}</div>
                    <div className="font-mono text-[11px] text-subtle-foreground">{device.id}</div>
                  </TableCell>
                  <TableCell>{disabled ? <Badge variant="outline">Disabled</Badge> : <Badge>Active</Badge>}</TableCell>
                  <TableCell className="tabular-nums">{activeKeys(device).length}</TableCell>
                  <TableCell className="text-muted-foreground">
                    {lastUsed ? formatRelative(lastUsed) : 'Never'}
                  </TableCell>
                  <TableCell className="text-muted-foreground">{formatDate(device.created_at)}</TableCell>
                  {manage && (
                    <TableCell>
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${device.name}`}>
                            <Ellipsis />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" className="w-44">
                          <DropdownMenuItem onSelect={() => setKeysOf(device.id)}>Manage keys</DropdownMenuItem>
                          {!archived && (
                            <>
                              <DropdownMenuItem onSelect={() => issueKey(device)}>New key</DropdownMenuItem>
                              <DropdownMenuItem onSelect={() => setRenaming(device)}>Rename</DropdownMenuItem>
                            </>
                          )}
                          <DropdownMenuSeparator />
                          {disabled ? (
                            <DropdownMenuItem onSelect={() => setDisabled.mutate({ id: device.id, disabled: false })}>
                              Enable
                            </DropdownMenuItem>
                          ) : (
                            <DropdownMenuItem variant="destructive" onSelect={() => setDisabling(device)}>
                              Disable
                            </DropdownMenuItem>
                          )}
                        </DropdownMenuContent>
                      </DropdownMenu>
                    </TableCell>
                  )}
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      )}

      <AddDeviceDialog
        orgID={orgID}
        vehicle={vehicle}
        open={adding}
        onOpenChange={setAdding}
        onCreated={(name, apiKey) => setSecret({ title: 'Device added', deviceName: name, apiKey })}
      />
      <RenameDeviceDialog orgID={orgID} vehicleID={vehicle.id} device={renaming} onClose={() => setRenaming(null)} />
      <KeysDialog
        orgID={orgID}
        vehicleID={vehicle.id}
        device={keysDevice}
        canCreate={!archived}
        creating={createKey.isPending}
        onCreate={(device) => {
          setKeysOf(null)
          issueKey(device)
        }}
        onClose={() => setKeysOf(null)}
      />
      <ConfirmDialog
        open={disabling !== null}
        onOpenChange={(open) => !open && setDisabling(null)}
        title={`Disable ${disabling?.name}?`}
        description="Its keys stop working within 15 minutes. You can enable it again later."
        action="Disable"
        onConfirm={() => setDisabled.mutateAsync({ id: disabling!.id, disabled: true })}
      />
      <SecretDialog secret={secret} onClose={() => setSecret(null)} />
    </Panel>
  )
}

function lastUsedAt(device: Device) {
  return device.keys.reduce<string | null>(
    (latest, k) => (k.last_used_at && (!latest || k.last_used_at > latest) ? k.last_used_at : latest),
    null,
  )
}

function AddDeviceDialog({
  orgID,
  vehicle,
  open,
  onOpenChange,
  onCreated,
}: {
  orgID: string
  vehicle: Vehicle
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (name: string, apiKey: string) => void
}) {
  const create = useCreateDevice(orgID, vehicle.id)
  const [name, setName] = useState('')

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          setName('')
          create.reset()
        }
        onOpenChange(next)
      }}
    >
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Add device</DialogTitle>
          <DialogDescription>A device can only upload data for {vehicle.name}.</DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            create.mutate(name, {
              onSuccess: (created) => {
                onOpenChange(false)
                setName('')
                onCreated(created.device.name, created.api_key)
              },
            })
          }}
        >
          <Field label="Name">
            <Input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="TCM"
              required
              autoFocus
              maxLength={100}
            />
          </Field>
          <FormError error={create.error} />
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={create.isPending}>
              Add device
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function RenameDeviceDialog({
  orgID,
  vehicleID,
  device,
  onClose,
}: {
  orgID: string
  vehicleID: string
  device: Device | null
  onClose: () => void
}) {
  return (
    <Dialog open={device !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Rename {device?.name}</DialogTitle>
          <DialogDescription>Uploads already sent keep pointing at this device.</DialogDescription>
        </DialogHeader>
        {device && <RenameForm orgID={orgID} vehicleID={vehicleID} device={device} onDone={onClose} />}
      </DialogContent>
    </Dialog>
  )
}

function RenameForm({
  orgID,
  vehicleID,
  device,
  onDone,
}: {
  orgID: string
  vehicleID: string
  device: Device
  onDone: () => void
}) {
  const rename = useRenameDevice(orgID, vehicleID)
  const [name, setName] = useState(device.name)
  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        rename.mutate({ id: device.id, name }, { onSuccess: onDone })
      }}
    >
      <Field label="Name">
        <Input value={name} onChange={(e) => setName(e.target.value)} required autoFocus maxLength={100} />
      </Field>
      <FormError error={rename.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={rename.isPending}>
          Save
        </Button>
      </DialogFooter>
    </form>
  )
}

function KeysDialog({
  orgID,
  vehicleID,
  device,
  canCreate,
  creating,
  onCreate,
  onClose,
}: {
  orgID: string
  vehicleID: string
  device: Device | null
  canCreate: boolean
  creating: boolean
  onCreate: (device: Device) => void
  onClose: () => void
}) {
  const revoke = useRevokeDeviceKey(orgID, vehicleID)
  const keys = device ? activeKeys(device) : []

  return (
    <Dialog
      open={device !== null}
      onOpenChange={(open) => {
        if (!open) {
          revoke.reset()
          onClose()
        }
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Keys for {device?.name}</DialogTitle>
          <DialogDescription>
            Add a new key before revoking the old one to rotate without downtime. A revoked key stops working within 15
            minutes.
          </DialogDescription>
        </DialogHeader>
        <div className="divide-y rounded-lg border">
          {keys.length === 0 && (
            <div className="px-3 py-6 text-center text-sm text-muted-foreground">No active keys</div>
          )}
          {keys.map((key) => (
            <div key={key.id} className="flex items-center gap-3 px-3 py-2.5">
              <KeyRound className="size-4 shrink-0 text-muted-foreground" />
              <div className="min-w-0 flex-1">
                <div className="truncate font-mono text-xs">{key.id}</div>
                <div className="text-xs text-muted-foreground">
                  Created {formatDate(key.created_at)} ·{' '}
                  {key.last_used_at ? `last used ${formatRelative(key.last_used_at)}` : 'never used'}
                  {key.expires_at && ` · expires ${formatRelative(key.expires_at)}`}
                </div>
              </div>
              <Button
                variant="outline"
                size="sm"
                disabled={revoke.isPending}
                onClick={() => revoke.mutate({ deviceID: device!.id, keyID: key.id })}
              >
                Revoke
              </Button>
            </div>
          ))}
        </div>
        <FormError error={revoke.error} />
        <DialogFooter>
          {canCreate && device && (
            <Button variant="outline" disabled={creating} onClick={() => onCreate(device)}>
              <Plus />
              New key
            </Button>
          )}
          <Button onClick={onClose}>Done</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function SecretDialog({ secret, onClose }: { secret: Secret | null; onClose: () => void }) {
  const [copied, setCopied] = useState(false)

  return (
    <Dialog
      open={secret !== null}
      onOpenChange={(open) => {
        if (!open) {
          setCopied(false)
          onClose()
        }
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{secret?.title}</DialogTitle>
          <DialogDescription>Copy this key onto {secret?.deviceName}. It won't be shown again.</DialogDescription>
        </DialogHeader>
        <div className="flex gap-2">
          <Input
            readOnly
            value={secret?.apiKey ?? ''}
            className="font-mono text-xs"
            onFocus={(e) => e.currentTarget.select()}
          />
          <Button
            variant="outline"
            onClick={async () => {
              await navigator.clipboard.writeText(secret!.apiKey)
              setCopied(true)
            }}
          >
            {copied ? <Check /> : <Copy />}
            {copied ? 'Copied' : 'Copy'}
          </Button>
        </div>
        <DialogFooter>
          <Button
            onClick={() => {
              setCopied(false)
              onClose()
            }}
          >
            Done
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
