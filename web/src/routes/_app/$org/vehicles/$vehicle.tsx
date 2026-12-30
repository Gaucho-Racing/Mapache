import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { useState, type ReactNode } from 'react'
import { DevicesPanel } from '@/components/app/devices-panel'
import { VehicleCANPanel } from '@/components/can/vehicle-can-panel'
import { UniversalSignalsPanel } from '@/components/signals/universal-signals-panel'
import { FormError } from '@/components/app/form'
import { ActivityStatus } from '@/components/ingest/activity-status'
import { PageHeader } from '@/components/app/page-header'
import { SettingRow } from '@/components/app/setting-row'
import { VehicleDialog } from '@/components/app/vehicle-dialog'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useAccess, useOrg } from '@/hooks/use-org'
import { ensureVehicle, useCurrentVehicle } from '@/hooks/use-vehicle'
import {
  displayName,
  membersQuery,
  useDisconnectAllDevices,
  useSetVehicleArchived,
  vehicleDevicesQuery,
} from '@/lib/core'
import { formatBytes, formatCompact, formatCount, formatDate, formatRelative } from '@/lib/format'
import { transports, vehicleSummaryQuery, type VehicleSummary } from '@/lib/ingest'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/_app/$org/vehicles/$vehicle')({
  beforeLoad: ({ context: { queryClient }, params }) => ensureVehicle(queryClient, params),
  component: VehicleDetails,
})

function VehicleDetails() {
  const org = useOrg()
  const access = useAccess(org.id)
  const vehicle = useCurrentVehicle()
  const navigate = useNavigate()
  const members = useQuery(membersQuery(org.id))
  const summary = useQuery(vehicleSummaryQuery(org.id, vehicle.id))
  const connections = useQuery(vehicleDevicesQuery(org.id, vehicle.id))
  const archive = useSetVehicleArchived(org.id)
  const disconnectAll = useDisconnectAllDevices(org.id)
  const [editing, setEditing] = useState<'details' | 'slug' | null>(null)
  const [archiving, setArchiving] = useState(false)
  const [disconnecting, setDisconnecting] = useState(false)

  const archived = vehicle.archived_at !== null
  const manage = access.can('vehicles.manage')
  const manageDevices = access.can('devices.manage')
  const connected = connections.data?.length ?? 0
  const byline = (entityID: string | null) => {
    const member = members.data?.find((m) => m.entity_id === entityID)
    return member ? ` by ${displayName(member)}` : ''
  }

  return (
    <>
      <PageHeader
        title={vehicle.name}
        scope="org"
        parent={
          <Link
            to="/$org/vehicles"
            params={{ org: org.slug }}
            className="truncate text-muted-foreground hover:text-foreground"
          >
            Vehicles
          </Link>
        }
      ></PageHeader>

      <div className="space-y-6 p-4 md:p-6">
        <section className="space-y-2">
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="font-display text-4xl leading-none font-bold">{vehicle.name}</h1>
            {archived ? (
              <Badge variant="outline">Archived</Badge>
            ) : (
              summary.data && <ActivityStatus lastAt={summary.data.last_upload_at} />
            )}
          </div>
          <p className="max-w-2xl text-sm text-muted-foreground">{vehicle.description || 'No description'}</p>
        </section>

        <FormError error={summary.error} />
        <VehicleStats summary={summary.data} connected={connections.data ? connected : undefined} />

        <div className="grid items-start gap-4 xl:grid-cols-12">
          <Panel title="Details" className={cn(manage || manageDevices ? 'xl:col-span-7' : 'xl:col-span-12')}>
            <dl className="divide-y text-sm">
              <Detail label="Slug">
                <span className="font-mono">{vehicle.slug}</span>
              </Detail>
              <Detail label="ID">
                <span className="font-mono text-xs">{vehicle.id}</span>
              </Detail>
              <Detail label="Added">
                {formatDate(vehicle.created_at)}
                {byline(vehicle.created_by)}
              </Detail>
              <Detail label="Last updated">
                {formatRelative(vehicle.updated_at)}
                {byline(vehicle.updated_by)}
              </Detail>
              {vehicle.archived_at && (
                <Detail label="Archived">
                  {formatDate(vehicle.archived_at)}
                  {byline(vehicle.archived_by)}
                </Detail>
              )}
            </dl>
          </Panel>

          {(manage || manageDevices) && (
            <Panel title="Manage" className="xl:col-span-5" bodyClassName="px-0 pb-0">
              <div className="divide-y border-t">
                {manage && !archived && (
                  <>
                    <SettingRow title="Edit details" description="Change its name and description.">
                      <Button variant="outline" size="sm" onClick={() => setEditing('details')}>
                        Edit
                      </Button>
                    </SettingRow>
                    <SettingRow title="Change slug" description="Change the name used in this car's links.">
                      <Button variant="outline" size="sm" onClick={() => setEditing('slug')}>
                        Change
                      </Button>
                    </SettingRow>
                  </>
                )}
                {manageDevices && (
                  <SettingRow
                    title="Disconnect every device"
                    description={connected ? 'Revoke every upload key for this car.' : 'No devices are connected.'}
                  >
                    <Button
                      variant="destructive"
                      size="sm"
                      disabled={connected === 0}
                      onClick={() => setDisconnecting(true)}
                    >
                      Disconnect all
                    </Button>
                  </SettingRow>
                )}
                {manage && (
                  <SettingRow
                    title={archived ? 'Unarchive' : 'Archive'}
                    description={
                      archived ? 'Bring it back to the vehicle switcher.' : 'Hide it from the vehicle switcher.'
                    }
                  >
                    {archived ? (
                      <Button
                        variant="outline"
                        size="sm"
                        disabled={archive.isPending}
                        onClick={() => archive.mutate({ id: vehicle.id, archived: false })}
                      >
                        Unarchive
                      </Button>
                    ) : (
                      <Button variant="destructive" size="sm" onClick={() => setArchiving(true)}>
                        Archive
                      </Button>
                    )}
                  </SettingRow>
                )}
              </div>
              <FormError error={archive.error} className="px-4 py-3" />
            </Panel>
          )}
        </div>

        <VehicleCANPanel org={org} vehicle={vehicle} manage={access.can('can.manage')} />
        <UniversalSignalsPanel org={org} vehicle={vehicle} manage={manage} />
        <DevicesPanel org={org} vehicle={vehicle} manage={manageDevices} />
      </div>

      <VehicleDialog
        vehicle={vehicle}
        fields={editing ?? 'details'}
        open={editing !== null}
        onOpenChange={(open) => !open && setEditing(null)}
        onSaved={(saved) => {
          if (saved.slug !== vehicle.slug) {
            void navigate({ to: '.', params: (prev) => ({ ...prev, vehicle: saved.slug }), replace: true })
          }
        }}
      />
      <ConfirmDialog
        open={archiving}
        onOpenChange={setArchiving}
        title={`Archive ${vehicle.name}?`}
        description="It leaves the vehicle switcher, can't be edited, and its devices can't upload to it. Its data is kept, and you can unarchive it later."
        action="Archive"
        onConfirm={() => archive.mutateAsync({ id: vehicle.id, archived: true })}
      />
      <ConfirmDialog
        open={disconnecting}
        onOpenChange={setDisconnecting}
        title={`Disconnect every device from ${vehicle.name}?`}
        description={`This revokes the upload keys of ${connected === 1 ? 'its connected device' : `all ${connected} connected devices`}. They stop working within 30 seconds and can't be restored; reconnect a device to give it a new key. Data already uploaded is kept.`}
        action="Disconnect all"
        confirmText={vehicle.slug}
        onConfirm={() => disconnectAll.mutateAsync(vehicle.id)}
      />
    </>
  )
}

function VehicleStats({ summary, connected }: { summary?: VehicleSummary; connected?: number }) {
  const [bytes, bytesUnit] = formatBytes(summary?.bytes ?? 0)
  const [weekBytes, weekBytesUnit] = formatBytes(summary?.bytes_week ?? 0)
  const [ago, agoUnit] = summary?.last_upload_at
    ? shortAgo(summary.last_upload_at)
    : [summary ? 'Never' : '—', undefined]
  return (
    <StatGrid className="grid-cols-2 md:grid-cols-3 xl:grid-cols-6">
      <Stat
        label="Signals collected"
        value={summary ? formatCompact(summary.signals) : '—'}
        hint={summary?.first_reading_at ? `since ${formatDate(summary.first_reading_at)}` : 'none yet'}
        size="lg"
      />
      <Stat
        label="Unique signals"
        value={summary ? formatCount(summary.unique_signals) : '—'}
        hint="reported by this car"
        size="lg"
      />
      <Stat
        label="Data received"
        value={summary ? bytes : '—'}
        unit={summary ? bytesUnit : undefined}
        hint={`${weekBytes} ${weekBytesUnit} this week`}
        size="lg"
      />
      <Stat
        label="Uploads"
        value={summary ? formatCompact(summary.uploads) : '—'}
        hint={`${formatCount(summary?.uploads_week ?? 0)} this week`}
        size="lg"
      />
      <Stat
        label="Devices"
        value={connected === undefined ? '—' : String(connected)}
        hint={summary ? `${summary.devices} ${summary.devices === 1 ? 'has' : 'have'} uploaded` : undefined}
        size="lg"
      />
      <Stat
        label="Last upload"
        value={ago}
        unit={agoUnit}
        hint={summary?.last_transport ? `over ${transports[summary.last_transport].label}` : 'no uploads yet'}
        size="lg"
      />
    </StatGrid>
  )
}

function shortAgo(iso: string): [string, string] {
  const seconds = Math.max(0, (Date.now() - Date.parse(iso)) / 1000)
  if (seconds < 60) return [String(Math.floor(seconds)), 's ago']
  if (seconds < 3600) return [String(Math.floor(seconds / 60)), 'min ago']
  if (seconds < 86_400) return [String(Math.floor(seconds / 3600)), 'h ago']
  return [String(Math.floor(seconds / 86_400)), 'd ago']
}

function Detail({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 py-2.5 first:pt-0 last:pb-0">
      <dt className="shrink-0 text-muted-foreground">{label}</dt>
      <dd className="min-w-0 truncate text-right">{children}</dd>
    </div>
  )
}
