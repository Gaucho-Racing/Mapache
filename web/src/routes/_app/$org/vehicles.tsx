import { createFileRoute, Link } from '@tanstack/react-router'
import { ArrowRight, CarFront, Ellipsis, Plus } from 'lucide-react'
import { useState } from 'react'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { VehicleDialog } from '@/components/app/vehicle-dialog'
import { NodeHealthLabel, VehicleStatus } from '@/components/app/vehicle-status'
import { Stat, StatGrid } from '@/components/hud/stat'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { useAccess, useOrg } from '@/hooks/use-org'
import { useTelemetry, useVehicles } from '@/hooks/use-vehicle'
import { useSetVehicleArchived, useUpdateOrg, type Vehicle } from '@/lib/core'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/_app/$org/vehicles')({
  component: Vehicles,
})

function Vehicles() {
  const org = useOrg()
  const access = useAccess(org.id)
  const vehicles = useVehicles()
  const manage = access.can('vehicles.manage')
  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState<Vehicle>()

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
          {vehicles.map((v) => (
            <VehicleCard key={v.id} vehicle={v} onEdit={() => setEditing(v)} />
          ))}
          {manage && (
            <button
              type="button"
              onClick={() => setCreating(true)}
              className="flex min-h-64 flex-col items-center justify-center gap-3 rounded-xl border border-dashed text-muted-foreground transition-colors outline-none hover:border-border-strong hover:bg-panel hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50"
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
    </>
  )
}

function VehicleCard({ vehicle, onEdit }: { vehicle: Vehicle; onEdit: () => void }) {
  const org = useOrg()
  const access = useAccess(org.id)
  const telemetry = useTelemetry(vehicle)
  const archive = useSetVehicleArchived(org.id)
  const updateOrg = useUpdateOrg(org.id)
  const archived = vehicle.archived_at !== null
  const isDefault = org.default_vehicle_id === vehicle.id
  const manage = access.can('vehicles.manage')
  const canSetDefault = access.can('org.update') && !archived && !isDefault

  return (
    <section
      className={cn('flex flex-col overflow-hidden rounded-xl border bg-panel shadow-xs', archived && 'opacity-75')}
    >
      <header className="flex items-start gap-3 px-4 pt-4">
        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex items-center gap-2">
            <h2 className="truncate font-display text-3xl leading-none font-bold">{vehicle.name}</h2>
            {isDefault && <Badge variant="outline">Default</Badge>}
          </div>
          <VehicleStatus vehicle={vehicle} />
        </div>
        {(manage || canSetDefault) && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon-sm" aria-label={`${vehicle.name} options`}>
                <Ellipsis />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-44">
              {manage && !archived && <DropdownMenuItem onSelect={onEdit}>Edit details</DropdownMenuItem>}
              {canSetDefault && (
                <DropdownMenuItem onSelect={() => updateOrg.mutate({ default_vehicle_id: vehicle.id })}>
                  Set as default
                </DropdownMenuItem>
              )}
              {manage && (
                <DropdownMenuItem onSelect={() => archive.mutate({ id: vehicle.id, archived: !archived })}>
                  {archived ? 'Unarchive' : 'Archive'}
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </header>

      <div className="flex-1 space-y-4 p-4">
        {vehicle.description && <p className="text-sm text-muted-foreground">{vehicle.description}</p>}
        {telemetry ? (
          <>
            <StatGrid className="grid-cols-4">
              <Stat label="Sessions" value={String(telemetry.sessions)} />
              <Stat label="Laps" value={telemetry.laps.toLocaleString()} />
              <Stat label="Distance" value={telemetry.distance.toLocaleString()} unit="mi" />
              <Stat label="Signals" value={String(telemetry.signals)} />
            </StatGrid>

            <div className="space-y-2">
              <div className="flex items-center justify-between text-xs">
                <span className="text-muted-foreground">Nodes</span>
                <span className="font-mono text-muted-foreground">
                  {telemetry.nodes.filter((n) => n.health !== 'offline').length}/{telemetry.nodes.length} reporting
                </span>
              </div>
              <ul className="grid grid-cols-2 gap-x-4 gap-y-1.5 sm:grid-cols-4">
                {telemetry.nodes.map((node) => (
                  <li key={node.name} className="flex items-center justify-between gap-2 text-sm">
                    <span className="truncate">{node.name}</span>
                    <NodeHealthLabel value={node.health} compact />
                  </li>
                ))}
              </ul>
            </div>
          </>
        ) : (
          <div className="flex min-h-32 items-center justify-center rounded-lg border border-dashed text-sm text-muted-foreground">
            No telemetry yet
          </div>
        )}
        <FormError error={archive.error ?? updateOrg.error} />
      </div>

      <footer className="flex items-center gap-3 border-t px-4 py-3">
        <span className="font-mono text-[11px] text-muted-foreground">{telemetry?.config ?? vehicle.slug}</span>
        <Button asChild variant="outline" size="sm" className="ml-auto">
          <Link to="/$org/$vehicle/dashboard" params={{ org: org.slug, vehicle: vehicle.slug }}>
            Open
            <ArrowRight />
          </Link>
        </Button>
      </footer>
    </section>
  )
}
