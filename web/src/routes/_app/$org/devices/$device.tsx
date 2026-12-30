import { useQuery } from '@tanstack/react-query'
import { canAssignmentsQuery } from '@/lib/can'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Cpu, Ellipsis, Plus } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { DeviceDialog } from '@/components/app/device-dialog'
import { DeviceKindIcon } from '@/components/app/device-kind'
import { FilterMenu } from '@/components/app/filter-menu'
import { FormError } from '@/components/app/form'
import { KafkaDialog } from '@/components/app/kafka-dialog'
import { KeyDialog, type IssuedKey } from '@/components/app/key-dialog'
import { PageHeader } from '@/components/app/page-header'
import { SettingRow } from '@/components/app/setting-row'
import { RadioOption } from '@/components/app/radio-option'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { ActivityCharts } from '@/components/ingest/activity-charts'
import { ActivityStatus } from '@/components/ingest/activity-status'
import { ProblemList } from '@/components/ingest/problems'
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
import { useAccess, useOrg } from '@/hooks/use-org'
import { useVehicles } from '@/hooks/use-vehicle'
import {
  devicesQuery,
  displayName,
  membersQuery,
  useConnectDevice,
  useDisconnectDevice,
  useRotateDeviceKey,
  useSetDeviceDisabled,
  useSetKafkaEnabled,
  type Connection,
  type Device,
  type Vehicle,
} from '@/lib/core'
import { deviceKinds } from '@/lib/device-kinds'
import { formatAgo, formatBytes, formatCompact, formatDate, formatRelative } from '@/lib/format'
import {
  activityRanges,
  deviceActivityQuery,
  latestAt,
  problemsQuery,
  transportOrder,
  transports,
  type ActivityRange,
  type StreamActivity,
  type Transport,
} from '@/lib/ingest'
import { cn } from '@/lib/utils'

type DeviceSearch = { range?: ActivityRange; vehicle?: string; transport?: Transport }

export const Route = createFileRoute('/_app/$org/devices/$device')({
  validateSearch: (search: Record<string, unknown>): DeviceSearch => ({
    range: activityRanges.find((r) => r.value === search.range)?.value,
    vehicle: typeof search.vehicle === 'string' ? search.vehicle : undefined,
    transport: transportOrder.find((t) => t === search.transport),
  }),
  component: DevicePage,
})

const PROBLEMS_SHOWN = 20

function DevicePage() {
  const org = useOrg()
  const params = Route.useParams()
  const devices = useQuery(devicesQuery(org.id))
  const device = devices.data?.find((d) => d.id === params.device)

  if (device) return <DeviceDetails device={device} />
  return (
    <>
      <PageHeader title="Device" scope="org" parent={<DevicesLink />} />
      <div className="p-4 md:p-6">
        <FormError error={devices.error} />
        {devices.data && (
          <div className="flex flex-col items-center gap-3 px-4 py-24 text-center">
            <span className="flex size-10 items-center justify-center rounded-lg border bg-panel text-muted-foreground">
              <Cpu className="size-4" />
            </span>
            <h2 className="font-medium">Device not found</h2>
            <p className="max-w-sm text-sm text-muted-foreground">
              It may belong to another organization, or the link is wrong.
            </p>
            <Button asChild size="sm" variant="outline">
              <Link to="/$org/devices" params={{ org: org.slug }}>
                Go to devices
              </Link>
            </Button>
          </div>
        )}
      </div>
    </>
  )
}

function DevicesLink() {
  const org = useOrg()
  return (
    <Link
      to="/$org/devices"
      params={{ org: org.slug }}
      className="truncate text-muted-foreground hover:text-foreground"
    >
      Devices
    </Link>
  )
}

function DeviceDetails({ device }: { device: Device }) {
  const org = useOrg()
  const access = useAccess(org.id)
  const vehicles = useVehicles()
  const members = useQuery(membersQuery(org.id))
  const search = Route.useSearch()
  const navigate = useNavigate({ from: Route.fullPath })
  const setDisabled = useSetDeviceDisabled(org.id)
  const [renaming, setRenaming] = useState(false)
  const [disabling, setDisabling] = useState(false)

  const manage = access.can('devices.manage')
  const disabled = device.disabled_at !== null
  const range = search.range ?? '24h'
  const rangeLabel = activityRanges.find((r) => r.value === range)!.label
  const setSearch = (next: Partial<DeviceSearch>) =>
    navigate({ search: (prev) => ({ ...prev, ...next }), replace: true, resetScroll: false })

  const activity = useQuery(deviceActivityQuery(org.id, device.id, range))
  const problems = useQuery(
    problemsQuery(
      org.id,
      range,
      { device_id: device.id, vehicle_id: search.vehicle, transport: search.transport },
      PROBLEMS_SHOWN,
    ),
  )

  const allStreams = activity.data?.streams ?? []
  const streams = allStreams
    .filter((s) => !search.vehicle || s.vehicle_id === search.vehicle)
    .filter((s) => !search.transport || s.transport === search.transport)
  const total = (pick: (s: StreamActivity) => number) => streams.reduce((sum, s) => sum + pick(s), 0)
  const messages = total((s) => s.messages)
  const flagged = total((s) => s.flagged)
  const [bytes, bytesUnit] = formatBytes(total((s) => s.bytes))
  const lastAt = latestAt(allStreams)

  const vehicleOf = (id: string) => vehicles.find((v) => v.id === id)
  const vehicleIDs = [
    ...new Set([...device.connections.map((c) => c.vehicle_id), ...allStreams.map((s) => s.vehicle_id)]),
  ]
  const byline = (entityID: string | null) => {
    const member = members.data?.find((m) => m.entity_id === entityID)
    return member ? ` by ${displayName(member)}` : ''
  }

  return (
    <>
      <PageHeader title={device.name} scope="org" parent={<DevicesLink />}></PageHeader>

      <div className="space-y-6 p-4 md:p-6">
        <section className="space-y-2">
          <div className="flex flex-wrap items-center gap-3">
            <DeviceKindIcon kind={device.kind} />
            <h1 className="font-display text-4xl leading-none font-bold">{device.name}</h1>
            {disabled ? <Badge variant="outline">Disabled</Badge> : activity.data && <ActivityStatus lastAt={lastAt} />}
          </div>
          <p className="text-sm text-muted-foreground">
            {deviceKinds[device.kind].label} · connected to {device.connections.length}{' '}
            {device.connections.length === 1 ? 'vehicle' : 'vehicles'}
            {lastAt && ` · last upload ${formatAgo(lastAt)}`}
          </p>
        </section>

        <div className="flex flex-wrap items-center gap-2">
          <FilterMenu
            value={range}
            options={activityRanges}
            onChange={(value) => setSearch({ range: value ?? undefined })}
          />
          <FilterMenu
            label="Vehicle"
            value={search.vehicle ?? null}
            options={vehicleIDs.map((id) => ({ value: id, label: vehicleOf(id)?.name ?? id }))}
            onChange={(value) => setSearch({ vehicle: value ?? undefined })}
          />
          <FilterMenu
            label="Transport"
            value={search.transport ?? null}
            options={transportOrder.map((t) => ({ value: t, label: transports[t].label }))}
            onChange={(value) => setSearch({ transport: value ?? undefined })}
          />
        </div>

        <FormError error={activity.error} />

        <StatGrid className="grid-cols-2 xl:grid-cols-4">
          <Stat
            label="Signals stored"
            value={formatCompact(total((s) => s.accepted))}
            hint={`${formatCompact(total((s) => s.rejected))} rejected`}
            size="lg"
          />
          <Stat
            label="Messages"
            value={formatCompact(messages)}
            hint={`${formatCompact(total((s) => s.refused))} refused`}
            size="lg"
          />
          <Stat
            label="With problems"
            value={formatCompact(flagged)}
            hint={
              messages > 0
                ? `${((flagged / messages) * 100).toFixed(flagged / messages < 0.1 ? 1 : 0)}% of messages`
                : '—'
            }
            size="lg"
          />
          <Stat label="Data received" value={bytes} unit={bytesUnit} hint={rangeLabel.toLowerCase()} size="lg" />
        </StatGrid>

        <div className="grid items-start gap-4 xl:grid-cols-12">
          <Panel title="Throughput" meta={rangeLabel} className="xl:col-span-8">
            {activity.data ? (
              <ActivityCharts activity={activity.data} streams={streams} />
            ) : (
              <div className="h-[340px]" />
            )}
          </Panel>
          <Panel
            title="Recent problems"
            meta={problems.data && `${problems.data.length}${problems.data.length === PROBLEMS_SHOWN ? '+' : ''}`}
            className="xl:col-span-4"
            bodyClassName="px-0 pb-0 max-h-[400px] overflow-y-auto"
          >
            <FormError error={problems.error} className="px-4 pb-3" />
            {problems.data && (
              <ProblemList
                problems={problems.data}
                describe={(p) => vehicleOf(p.vehicle_id)?.name ?? p.vehicle_id}
                empty="No problems in this range."
              />
            )}
          </Panel>
        </div>

        <ConnectionsPanel device={device} streams={allStreams} manage={manage} />

        <div className="grid items-start gap-4 xl:grid-cols-12">
          <Panel title="Details" className={cn(manage ? 'xl:col-span-7' : 'xl:col-span-12')}>
            <dl className="divide-y text-sm">
              <Detail label="Type">{deviceKinds[device.kind].label}</Detail>
              <Detail label="ID">
                <span className="font-mono text-xs">{device.id}</span>
              </Detail>
              <Detail label="Added">
                {formatDate(device.created_at)}
                {byline(device.created_by)}
              </Detail>
              <Detail label="Last updated">
                {formatRelative(device.updated_at)}
                {byline(device.updated_by)}
              </Detail>
              {device.disabled_at && <Detail label="Disabled">{formatDate(device.disabled_at)}</Detail>}
            </dl>
          </Panel>

          {manage && (
            <Panel title="Manage" className="xl:col-span-5" bodyClassName="px-0 pb-0">
              <div className="divide-y border-t">
                <SettingRow title="Rename" description="Change the name shown across the organization.">
                  <Button variant="outline" size="sm" onClick={() => setRenaming(true)}>
                    Rename
                  </Button>
                </SettingRow>
                {disabled ? (
                  <SettingRow title="Enable" description="Let its upload keys work again.">
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={setDisabled.isPending}
                      onClick={() => setDisabled.mutate({ id: device.id, disabled: false })}
                    >
                      Enable
                    </Button>
                  </SettingRow>
                ) : (
                  <SettingRow title="Disable" description="Stop all of its upload keys.">
                    <Button variant="destructive" size="sm" onClick={() => setDisabling(true)}>
                      Disable
                    </Button>
                  </SettingRow>
                )}
              </div>
              <FormError error={setDisabled.error} className="px-4 py-3" />
            </Panel>
          )}
        </div>
      </div>

      <DeviceDialog orgID={org.id} device={renaming ? device : undefined} open={renaming} onOpenChange={setRenaming} />
      <ConfirmDialog
        open={disabling}
        onOpenChange={setDisabling}
        title={`Disable ${device.name}?`}
        description="All of its upload keys stop working within 15 minutes. Data it already uploaded is kept, and you can enable it again later."
        action="Disable"
        onConfirm={() => setDisabled.mutateAsync({ id: device.id, disabled: true })}
      />
    </>
  )
}

function ConnectionsPanel({ device, streams, manage }: { device: Device; streams: StreamActivity[]; manage: boolean }) {
  const org = useOrg()
  const vehicles = useVehicles()
  const rotate = useRotateDeviceKey(org.id)
  const disconnect = useDisconnectDevice(org.id)
  const setKafka = useSetKafkaEnabled(org.id)
  const [connecting, setConnecting] = useState(false)
  const [enablingKafka, setEnablingKafka] = useState<Connection | null>(null)
  const [disablingKafka, setDisablingKafka] = useState<Connection | null>(null)
  const [rotating, setRotating] = useState<Connection | null>(null)
  const [removing, setRemoving] = useState<Connection | null>(null)
  const [issued, setIssued] = useState<IssuedKey | null>(null)

  const vehicleOf = (id: string) => vehicles.find((v) => v.id === id)
  const vehicleName = (id: string | undefined) => (id && vehicleOf(id)?.name) || 'this vehicle'
  const keyFor = (vehicleID: string, apiKey: string, title: string) =>
    setIssued({
      title,
      description: `Copy this key onto ${device.name} to upload data for ${vehicleName(vehicleID)}.`,
      apiKey,
    })

  return (
    <Panel
      title="Connections"
      meta={`${device.connections.length} ${device.connections.length === 1 ? 'vehicle' : 'vehicles'}`}
      bodyClassName="px-0 pb-0"
      actions={
        manage && (
          <Button variant="outline" size="sm" onClick={() => setConnecting(true)}>
            <Plus />
            Connect to vehicle
          </Button>
        )
      }
    >
      {device.connections.length === 0 ? (
        <div className="flex flex-col items-center gap-2 border-t px-4 py-10 text-center">
          <Cpu className="size-5 text-muted-foreground" />
          <div className="text-sm font-medium">Not connected to any vehicle</div>
          <p className="max-w-sm text-xs text-muted-foreground">
            Connect it to a vehicle to get an upload key for that vehicle.
          </p>
        </div>
      ) : (
        <div className="divide-y border-t">
          {device.connections.map((c) => (
            <ConnectionRow
              key={c.vehicle_id}
              connection={c}
              vehicle={vehicleOf(c.vehicle_id)}
              streams={streams.filter((s) => s.vehicle_id === c.vehicle_id)}
              onEnableKafka={
                manage && !vehicleOf(c.vehicle_id)?.archived_at
                  ? () => {
                      setKafka.reset()
                      setEnablingKafka(c)
                    }
                  : undefined
              }
              actions={
                manage && (
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${vehicleName(c.vehicle_id)}`}>
                        <Ellipsis />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end" className="w-52">
                      {!vehicleOf(c.vehicle_id)?.archived_at && (
                        <DropdownMenuItem onSelect={() => setRotating(c)}>New upload key</DropdownMenuItem>
                      )}
                      {c.kafka_enabled_at && (
                        <DropdownMenuItem onSelect={() => setDisablingKafka(c)}>Turn off Kafka ingest</DropdownMenuItem>
                      )}
                      <DropdownMenuItem variant="destructive" onSelect={() => setRemoving(c)}>
                        Disconnect
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                )
              }
            />
          ))}
        </div>
      )}

      <ConnectVehicleDialog
        device={device}
        open={connecting}
        onOpenChange={setConnecting}
        onConnected={(vehicle, apiKey) => keyFor(vehicle.id, apiKey, `Connected to ${vehicle.name}`)}
      />
      <ConfirmDialog
        open={rotating !== null}
        onOpenChange={(open) => !open && setRotating(null)}
        title={`Replace the upload key for ${vehicleName(rotating?.vehicle_id)}?`}
        description="The current key stops working within 15 minutes, so update the device right away."
        action="Replace key"
        onConfirm={async () => {
          const vehicleID = rotating!.vehicle_id
          const result = await rotate.mutateAsync({ vehicleID, deviceID: device.id })
          keyFor(vehicleID, result.api_key, 'New upload key')
        }}
      />
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => !open && setRemoving(null)}
        title={`Disconnect from ${vehicleName(removing?.vehicle_id)}?`}
        description="Its key for this vehicle stops working within 15 minutes. Data it already uploaded is kept."
        action="Disconnect"
        onConfirm={() => disconnect.mutateAsync({ vehicleID: removing!.vehicle_id, deviceID: device.id })}
      />
      <KeyDialog issued={issued} onClose={() => setIssued(null)} />
      <KafkaDialog
        target={
          enablingKafka && {
            deviceName: device.name,
            vehicleName: vehicleName(enablingKafka.vehicle_id),
            keyID: enablingKafka.key.id,
          }
        }
        pending={setKafka.isPending}
        error={setKafka.error}
        onClose={() => setEnablingKafka(null)}
        onEnable={() =>
          setKafka.mutate(
            { vehicleID: enablingKafka!.vehicle_id, deviceID: device.id, enabled: true },
            { onSuccess: () => setEnablingKafka(null) },
          )
        }
      />
      <ConfirmDialog
        open={disablingKafka !== null}
        onOpenChange={(open) => !open && setDisablingKafka(null)}
        title={`Turn off Kafka ingest for ${vehicleName(disablingKafka?.vehicle_id)}?`}
        description="Its Kafka clients are cut off right away. Records they already produced are still ingested, and HTTP and MQTT keep working."
        action="Turn off"
        onConfirm={() =>
          setKafka.mutateAsync({ vehicleID: disablingKafka!.vehicle_id, deviceID: device.id, enabled: false })
        }
      />
    </Panel>
  )
}

function ConnectionRow({
  connection: c,
  vehicle,
  streams,
  actions,
  onEnableKafka,
}: {
  connection: Connection
  vehicle: Vehicle | undefined
  streams: StreamActivity[]
  actions: ReactNode
  onEnableKafka?: () => void
}) {
  const org = useOrg()
  const keyID = c.key.id
  const used = transportOrder.flatMap((t) => {
    const stream = streams.find((s) => s.transport === t)
    return stream ? [stream] : []
  })
  const lastAt = latestAt(streams)
  const assignments = useQuery(canAssignmentsQuery(org.id, c.vehicle_id)).data ?? []
  const can = assignments.find((a) => a.state === 'current') ?? assignments.find((a) => a.state === 'scheduled')

  return (
    <div className="space-y-3 px-4 py-4">
      <div className="flex items-start gap-3">
        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            {vehicle ? (
              <Link
                to="/$org/vehicles/$vehicle"
                params={{ org: org.slug, vehicle: vehicle.slug }}
                className="font-medium hover:underline"
              >
                {vehicle.name}
              </Link>
            ) : (
              <span className="font-medium">{c.vehicle_id}</span>
            )}
            {vehicle?.archived_at && <Badge variant="outline">Archived</Badge>}
            <ActivityStatus lastAt={lastAt} />
          </div>
          <div className="text-xs text-muted-foreground">
            Connected {formatDate(c.created_at)} · {lastAt ? `last upload ${formatAgo(lastAt)}` : 'no uploads yet'}
          </div>
        </div>
        {used.length > 0 && (
          <div className="hidden items-center gap-4 pt-0.5 sm:flex">
            {used.map((s) => (
              <span key={s.transport} className="inline-flex items-center gap-1.5 text-xs" title="Messages in range">
                <span className="size-2 rounded-full" style={{ background: transports[s.transport].color }} />
                {transports[s.transport].label}
                <span className="font-mono text-muted-foreground tabular-nums">{formatCompact(s.messages)}</span>
              </span>
            ))}
          </div>
        )}
        {actions}
      </div>

      <div className="overflow-hidden rounded-lg border text-sm">
        <div className="grid grid-cols-[7rem_minmax(0,1fr)] items-baseline">
          <AddressCell row={1} col={1} className="text-muted-foreground">
            Upload key
          </AddressCell>
          <AddressCell row={1} col={2} className="font-mono text-xs">
            {keyID}
          </AddressCell>
        </div>
        <div className="grid grid-cols-[7rem_minmax(0,1fr)_minmax(0,1fr)] border-t">
          <AddressCell row={1} col={2} className="text-xs font-medium text-muted-foreground">
            Signals
          </AddressCell>
          <AddressCell row={1} col={3} className="border-l text-xs">
            <span className="font-medium text-muted-foreground">CAN frames</span>
            {can && (
              <>
                <span className="text-muted-foreground"> · </span>
                <Link
                  to="/$org/can-databases/$database"
                  params={{ org: org.slug, database: can.database.id }}
                  search={{ version: can.version.id }}
                  className="font-medium text-hud underline-offset-4 hover:underline"
                >
                  {can.database.name} v{can.version.number}
                </Link>
                {can.state === 'scheduled' && (
                  <span className="text-muted-foreground"> from {formatDate(can.effective_from)}</span>
                )}
              </>
            )}
          </AddressCell>

          <AddressCell row={2} col={1} className="border-t text-muted-foreground">
            HTTP
          </AddressCell>
          <AddressCell row={2} col={2} className="border-t font-mono text-xs">
            POST /api/ingest/signals
          </AddressCell>

          <AddressCell row={3} col={1} className="border-t text-muted-foreground">
            MQTT
          </AddressCell>
          <AddressCell row={3} col={2} className="border-t font-mono text-xs">
            ingest/{keyID}/signals
          </AddressCell>

          <AddressCell row={4} col={1} className="border-t text-muted-foreground">
            <span className="inline-flex items-center gap-1.5">
              Kafka <Badge variant="beta">Beta</Badge>
            </span>
          </AddressCell>
          <AddressCell
            row={4}
            col={2}
            span={c.kafka_enabled_at || !can ? 1 : 2}
            className={cn('border-t', c.kafka_enabled_at && 'font-mono text-xs')}
          >
            {c.kafka_enabled_at ? (
              `ingest.${keyID}.signals`
            ) : (
              <span className="text-muted-foreground">
                Not enabled
                {onEnableKafka && (
                  <>
                    {' · '}
                    <button
                      type="button"
                      onClick={onEnableKafka}
                      className="font-medium text-hud underline-offset-4 outline-none hover:underline focus-visible:underline"
                    >
                      Enable Kafka ingest
                    </button>
                  </>
                )}
              </span>
            )}
          </AddressCell>

          {can ? (
            <>
              <AddressCell row={2} col={3} className="border-t border-l font-mono text-xs">
                POST /api/ingest/frames
              </AddressCell>
              <AddressCell row={3} col={3} className="border-t border-l font-mono text-xs">
                ingest/{keyID}/frames
              </AddressCell>
              {c.kafka_enabled_at && (
                <AddressCell row={4} col={3} className="border-t border-l font-mono text-xs">
                  ingest.{keyID}.frames
                </AddressCell>
              )}
            </>
          ) : (
            <AddressCell row={2} col={3} rows={3} className="flex flex-col justify-center gap-1 border-t border-l">
              <span className="text-muted-foreground">No CAN Database on this vehicle.</span>
              {vehicle && (
                <Link
                  to="/$org/vehicles/$vehicle"
                  params={{ org: org.slug, vehicle: vehicle.slug }}
                  className="font-medium text-hud underline-offset-4 hover:underline"
                >
                  Choose one to upload frames
                </Link>
              )}
            </AddressCell>
          )}

          <AddressCell row={5} col={1} className="border-t text-muted-foreground">
            Errors
          </AddressCell>
          <AddressCell
            row={5}
            col={2}
            span={2}
            className="space-y-0.5 border-t font-mono text-xs text-muted-foreground"
          >
            <div>ingest/{keyID}/errors</div>
            {c.kafka_enabled_at && <div>ingest.{keyID}.errors</div>}
          </AddressCell>
        </div>
      </div>
    </div>
  )
}

function ConnectVehicleDialog({
  device,
  open,
  onOpenChange,
  onConnected,
}: {
  device: Device
  open: boolean
  onOpenChange: (open: boolean) => void
  onConnected: (vehicle: Vehicle, apiKey: string) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Connect to vehicle</DialogTitle>
          <DialogDescription>
            {device.name} gets its own key for the vehicle. Its keys for other vehicles keep working.
          </DialogDescription>
        </DialogHeader>
        <ConnectForm
          device={device}
          onDone={() => onOpenChange(false)}
          onConnected={(vehicle, apiKey) => {
            onOpenChange(false)
            onConnected(vehicle, apiKey)
          }}
        />
      </DialogContent>
    </Dialog>
  )
}

function ConnectForm({
  device,
  onDone,
  onConnected,
}: {
  device: Device
  onDone: () => void
  onConnected: (vehicle: Vehicle, apiKey: string) => void
}) {
  const org = useOrg()
  const vehicles = useVehicles()
  const connect = useConnectDevice(org.id)
  const available = vehicles.filter((v) => !v.archived_at && !device.connections.some((c) => c.vehicle_id === v.id))
  const [picked, setPicked] = useState<string | null>(null)
  const choice = picked ?? available[0]?.id ?? null

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        const vehicle = available.find((v) => v.id === choice)
        if (!vehicle) return
        connect.mutate(
          { vehicleID: vehicle.id, deviceID: device.id },
          { onSuccess: (result) => onConnected(vehicle, result.api_key) },
        )
      }}
    >
      {available.length === 0 ? (
        <div className="rounded-lg border px-4 py-6 text-center text-sm text-muted-foreground">
          {vehicles.some((v) => !v.archived_at)
            ? `${device.name} is already connected to every active vehicle.`
            : 'This organization has no active vehicles.'}{' '}
          <Link
            to="/$org/vehicles"
            params={{ org: org.slug }}
            className="font-medium text-hud underline-offset-4 hover:underline"
          >
            Go to vehicles
          </Link>
        </div>
      ) : (
        <div role="radiogroup" className="divide-y overflow-hidden rounded-lg border">
          {available.map((v) => (
            <RadioOption key={v.id} selected={choice === v.id} onSelect={() => setPicked(v.id)}>
              <div className="font-medium">{v.name}</div>
              <div className="font-mono text-xs text-muted-foreground">{v.slug}</div>
            </RadioOption>
          ))}
        </div>
      )}
      <FormError error={connect.error} />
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

function Detail({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 py-2.5 first:pt-0 last:pb-0">
      <dt className="shrink-0 text-muted-foreground">{label}</dt>
      <dd className="min-w-0 truncate text-right">{children}</dd>
    </div>
  )
}

function AddressCell({
  row,
  col,
  span = 1,
  rows = 1,
  className,
  children,
}: {
  row: number
  col: number
  span?: number
  rows?: number
  className?: string
  children?: ReactNode
}) {
  return (
    <div
      className={cn('min-w-0 px-3 py-2 break-all', className)}
      style={{ gridRow: `${row} / span ${rows}`, gridColumn: `${col} / span ${span}` }}
    >
      {children}
    </div>
  )
}
