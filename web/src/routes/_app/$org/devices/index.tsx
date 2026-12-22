import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { ChevronRight, Cpu, Ellipsis, Plus } from 'lucide-react'
import { useState } from 'react'
import { DeviceDialog } from '@/components/app/device-dialog'
import { DeviceKindIcon } from '@/components/app/device-kind'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { Panel } from '@/components/hud/panel'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useAccess, useOrg } from '@/hooks/use-org'
import { useVehicles } from '@/hooks/use-vehicle'
import { devicesQuery, useSetDeviceDisabled, type Device } from '@/lib/core'
import { deviceKinds } from '@/lib/device-kinds'
import { formatAgo, formatDate } from '@/lib/format'
import { lastUploadAt, orgActivityQuery } from '@/lib/ingest'
import { ActivityStatus } from '@/components/ingest/activity-status'

export const Route = createFileRoute('/_app/$org/devices/')({
  component: Devices,
})

function Devices() {
  const org = useOrg()
  const access = useAccess(org.id)
  const vehicles = useVehicles()
  const devices = useQuery(devicesQuery(org.id))
  const activity = useQuery(orgActivityQuery(org.id))
  const setDisabled = useSetDeviceDisabled(org.id)
  const manage = access.can('devices.manage')
  const [adding, setAdding] = useState(false)
  const [renaming, setRenaming] = useState<Device>()
  const [disabling, setDisabling] = useState<Device | null>(null)

  const list = devices.data ?? []
  const vehicleOf = (id: string) => vehicles.find((v) => v.id === id)

  return (
    <>
      <PageHeader title="Devices" scope="org">
        {manage && (
          <Button size="sm" onClick={() => setAdding(true)}>
            <Plus />
            Add device
          </Button>
        )}
      </PageHeader>

      <div className="p-4 md:p-6">
        {devices.data && list.length === 0 ? (
          <div className="flex flex-col items-center gap-3 px-4 py-24 text-center">
            <span className="flex size-10 items-center justify-center rounded-lg border bg-panel text-muted-foreground">
              <Cpu className="size-4" />
            </span>
            <h2 className="font-medium">No devices yet</h2>
            <p className="max-w-sm text-sm text-muted-foreground">
              {manage
                ? 'Add the phones and loggers that upload data, then connect each one to the vehicles it records.'
                : 'Ask an admin of this organization to add one.'}
            </p>
            {manage && (
              <Button size="sm" onClick={() => setAdding(true)}>
                <Plus />
                Add device
              </Button>
            )}
          </div>
        ) : (
          <Panel title="Devices" meta={devices.data && `${list.length} total`} bodyClassName="px-0 pb-0">
            <FormError error={devices.error ?? setDisabled.error} className="px-4 pb-3" />
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Device</TableHead>
                  <TableHead>Type</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Vehicles</TableHead>
                  <TableHead>Last upload</TableHead>
                  <TableHead>Added</TableHead>
                  <TableHead className="w-10" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {list.map((device) => {
                  const lastUpload = lastUploadAt(activity.data?.streams ?? [], { deviceID: device.id })
                  return (
                    <TableRow
                      key={device.id}
                      className="relative cursor-pointer has-[a:focus-visible]:ring-[3px] has-[a:focus-visible]:ring-ring/50 has-[a:focus-visible]:ring-inset"
                    >
                      <TableCell>
                        <div className="flex items-center gap-3">
                          <DeviceKindIcon kind={device.kind} />
                          <div className="min-w-0">
                            <Link
                              to="/$org/devices/$device"
                              params={{ org: org.slug, device: device.id }}
                              className="font-medium outline-none after:absolute after:inset-0"
                            >
                              {device.name}
                            </Link>
                            <div className="font-mono text-[11px] text-subtle-foreground">{device.id}</div>
                          </div>
                        </div>
                      </TableCell>
                      <TableCell className="text-muted-foreground">{deviceKinds[device.kind].label}</TableCell>
                      <TableCell>
                        {device.disabled_at ? (
                          <Badge variant="outline">Disabled</Badge>
                        ) : (
                          activity.data && <ActivityStatus lastAt={lastUpload} />
                        )}
                      </TableCell>
                      <TableCell>
                        {device.connections.length === 0 ? (
                          <span className="text-muted-foreground">None</span>
                        ) : (
                          <div className="flex flex-wrap gap-1">
                            {device.connections.map((c) => {
                              const vehicle = vehicleOf(c.vehicle_id)
                              return vehicle ? (
                                <Link
                                  key={c.vehicle_id}
                                  to="/$org/vehicles/$vehicle"
                                  params={{ org: org.slug, vehicle: vehicle.slug }}
                                  className="relative z-10"
                                >
                                  <Badge variant="outline" className="hover:text-foreground">
                                    {vehicle.name}
                                  </Badge>
                                </Link>
                              ) : null
                            })}
                          </div>
                        )}
                      </TableCell>
                      <TableCell className="text-muted-foreground">
                        {lastUpload ? formatAgo(lastUpload) : 'Never'}
                      </TableCell>
                      <TableCell className="text-muted-foreground">{formatDate(device.created_at)}</TableCell>
                      <TableCell>
                        {manage ? (
                          <DropdownMenu>
                            <DropdownMenuTrigger asChild>
                              <Button
                                variant="ghost"
                                size="icon-sm"
                                className="relative z-10"
                                aria-label={`Actions for ${device.name}`}
                              >
                                <Ellipsis />
                              </Button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end" className="w-40">
                              <DropdownMenuItem onSelect={() => setRenaming(device)}>Rename</DropdownMenuItem>
                              {device.disabled_at ? (
                                <DropdownMenuItem
                                  onSelect={() => setDisabled.mutate({ id: device.id, disabled: false })}
                                >
                                  Enable
                                </DropdownMenuItem>
                              ) : (
                                <DropdownMenuItem variant="destructive" onSelect={() => setDisabling(device)}>
                                  Disable
                                </DropdownMenuItem>
                              )}
                            </DropdownMenuContent>
                          </DropdownMenu>
                        ) : (
                          <ChevronRight className="size-4 text-muted-foreground" />
                        )}
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          </Panel>
        )}
      </div>

      <DeviceDialog orgID={org.id} open={adding} onOpenChange={setAdding} />
      <DeviceDialog
        orgID={org.id}
        device={renaming}
        open={renaming !== undefined}
        onOpenChange={(open) => !open && setRenaming(undefined)}
      />
      <ConfirmDialog
        open={disabling !== null}
        onOpenChange={(open) => !open && setDisabling(null)}
        title={`Disable ${disabling?.name}?`}
        description="All of its upload keys stop working within 15 minutes. You can enable it again later."
        action="Disable"
        onConfirm={() => setDisabled.mutateAsync({ id: disabling!.id, disabled: true })}
      />
    </>
  )
}
