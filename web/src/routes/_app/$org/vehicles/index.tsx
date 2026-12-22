import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { CarFront, ChevronRight, Ellipsis, Plus } from 'lucide-react'
import { useState } from 'react'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { VehicleDialog } from '@/components/app/vehicle-dialog'
import { VehicleStatus } from '@/components/app/vehicle-status'
import { ActivityStatus } from '@/components/ingest/activity-status'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { useAccess, useOrg } from '@/hooks/use-org'
import { useVehicles } from '@/hooks/use-vehicle'
import { devicesQuery, useSetVehicleArchived, type Vehicle } from '@/lib/core'
import { formatAgo } from '@/lib/format'
import { lastUploadAt, orgActivityQuery } from '@/lib/ingest'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/_app/$org/vehicles/')({
  component: Vehicles,
})

function Vehicles() {
  const org = useOrg()
  const access = useAccess(org.id)
  const vehicles = useVehicles()
  const manage = access.can('vehicles.manage')
  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState<Vehicle>()
  const [archiving, setArchiving] = useState<Vehicle | null>(null)
  const archive = useSetVehicleArchived(org.id)
  const activity = useQuery(orgActivityQuery(org.id))
  const devices = useQuery(devicesQuery(org.id))
  const connectedTo = (vehicleID: string) =>
    devices.data?.filter((d) => d.connections.some((c) => c.vehicle_id === vehicleID)).length

  return (
    <>
      <PageHeader title="Vehicles" scope="org">
        {manage && (
          <Button size="sm" onClick={() => setCreating(true)}>
            <Plus />
            Add vehicle
          </Button>
        )}
      </PageHeader>

      {vehicles.length === 0 ? (
        <div className="flex flex-col items-center gap-3 px-4 py-24 text-center">
          <span className="flex size-10 items-center justify-center rounded-lg border bg-panel text-muted-foreground">
            <CarFront className="size-4" />
          </span>
          <h2 className="font-medium">No vehicles yet</h2>
          <p className="max-w-sm text-sm text-muted-foreground">
            {manage
              ? 'Add your first car to start collecting telemetry.'
              : 'Ask an admin of this organization to add one.'}
          </p>
          {manage && (
            <Button size="sm" onClick={() => setCreating(true)}>
              <Plus />
              Add vehicle
            </Button>
          )}
        </div>
      ) : (
        <div className="grid gap-4 p-4 md:p-6 lg:grid-cols-2 2xl:grid-cols-3">
          <FormError error={archive.error} className="lg:col-span-2 2xl:col-span-3" />
          {vehicles.map((v) => (
            <VehicleCard
              key={v.id}
              vehicle={v}
              lastUpload={activity.data ? lastUploadAt(activity.data.streams, { vehicleID: v.id }) : undefined}
              devices={connectedTo(v.id)}
              onEdit={() => setEditing(v)}
              onArchive={() => setArchiving(v)}
              onUnarchive={() => archive.mutate({ id: v.id, archived: false })}
            />
          ))}
          {manage && (
            <button
              type="button"
              onClick={() => setCreating(true)}
              className="flex min-h-44 flex-col items-center justify-center gap-3 rounded-xl border border-dashed text-muted-foreground transition-colors outline-none hover:border-border-strong hover:bg-panel hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50"
            >
              <span className="flex size-10 items-center justify-center rounded-lg border bg-panel">
                <Plus className="size-4" />
              </span>
              <span className="text-sm font-medium">Add a vehicle</span>
              <span className="max-w-60 text-center text-xs">Register another car for this organization.</span>
            </button>
          )}
        </div>
      )}

      <VehicleDialog open={creating} onOpenChange={setCreating} />
      <VehicleDialog
        vehicle={editing}
        open={editing !== undefined}
        onOpenChange={(open) => !open && setEditing(undefined)}
      />
      <ConfirmDialog
        open={archiving !== null}
        onOpenChange={(open) => !open && setArchiving(null)}
        title={`Archive ${archiving?.name}?`}
        description="It leaves the vehicle switcher, can't be edited, and its devices can't upload to it. Its data is kept, and you can unarchive it later."
        action="Archive"
        onConfirm={() => archive.mutateAsync({ id: archiving!.id, archived: true })}
      />
    </>
  )
}

function VehicleCard({
  vehicle,
  lastUpload,
  devices,
  onEdit,
  onArchive,
  onUnarchive,
}: {
  vehicle: Vehicle
  lastUpload?: string | null
  devices?: number
  onEdit: () => void
  onArchive: () => void
  onUnarchive: () => void
}) {
  const org = useOrg()
  const access = useAccess(org.id)
  const archived = vehicle.archived_at !== null
  const manage = access.can('vehicles.manage')

  return (
    <section
      className={cn(
        'relative flex flex-col overflow-hidden rounded-xl border bg-panel shadow-xs transition-colors has-[a:focus-visible]:ring-[3px] has-[a:focus-visible]:ring-ring/50 has-[a:hover]:border-border-strong',
        archived && 'opacity-75',
      )}
    >
      <header className="flex items-start gap-3 px-4 pt-4">
        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex items-center gap-2">
            <h2 className="truncate font-display text-3xl leading-none font-bold">
              <Link
                to="/$org/vehicles/$vehicle"
                params={{ org: org.slug, vehicle: vehicle.slug }}
                className="outline-none after:absolute after:inset-0"
              >
                {vehicle.name}
              </Link>
            </h2>
          </div>
          <VehicleStatus vehicle={vehicle} />
        </div>
        {manage && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon-sm" className="relative z-10" aria-label={`${vehicle.name} options`}>
                <Ellipsis />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-44">
              {!archived && <DropdownMenuItem onSelect={onEdit}>Edit details</DropdownMenuItem>}
              {archived ? (
                <DropdownMenuItem onSelect={onUnarchive}>Unarchive</DropdownMenuItem>
              ) : (
                <DropdownMenuItem variant="destructive" onSelect={onArchive}>
                  Archive
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </header>

      <div className="flex-1 space-y-3 p-4">
        <p className="text-sm text-muted-foreground">{vehicle.description || 'No description'}</p>
      </div>

      <footer className="flex items-center gap-3 border-t px-4 py-3 text-xs text-muted-foreground">
        <span className="font-mono text-[11px]">{vehicle.slug}</span>
        <span className="ml-auto flex items-center gap-3">
          {devices !== undefined && (
            <span>
              {devices} {devices === 1 ? 'device' : 'devices'}
            </span>
          )}
          {lastUpload !== undefined &&
            (lastUpload ? (
              <span className="inline-flex items-center gap-2">
                <ActivityStatus lastAt={lastUpload} />
                <span>{formatAgo(lastUpload)}</span>
              </span>
            ) : (
              <ActivityStatus lastAt={null} />
            ))}
        </span>
        <ChevronRight className="size-4" />
      </footer>
    </section>
  )
}
