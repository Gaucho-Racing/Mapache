import { createFileRoute, Link } from '@tanstack/react-router'
import { ArrowRight, Ellipsis, Plus } from 'lucide-react'
import { PageHeader } from '@/components/app/page-header'
import { NodeHealthLabel, VehicleStatus } from '@/components/app/vehicle-status'
import { Stat, StatGrid } from '@/components/hud/stat'
import { Button } from '@/components/ui/button'
import { useOrg } from '@/hooks/use-org'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { cn } from '@/lib/utils'
import { vehicles, type Vehicle } from '@/mocks/vehicles'

export const Route = createFileRoute('/_app/$org/vehicles')({
  component: Vehicles,
})

function Vehicles() {
  return (
    <>
      <PageHeader title="Vehicles" scope="org">
        <Button size="sm">
          <Plus />
          Add vehicle
        </Button>
      </PageHeader>

      <div className="grid gap-4 p-4 md:p-6 lg:grid-cols-2 2xl:grid-cols-3">
        {vehicles.map((v) => (
          <VehicleCard key={v.id} vehicle={v} />
        ))}
        <button
          type="button"
          className="flex min-h-64 flex-col items-center justify-center gap-3 rounded-xl border border-dashed text-muted-foreground transition-colors outline-none hover:border-border-strong hover:bg-panel hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50"
        >
          <span className="flex size-10 items-center justify-center rounded-lg border bg-panel">
            <Plus className="size-4" />
          </span>
          <span className="text-sm font-medium">Add a vehicle</span>
          <span className="max-w-60 text-center text-xs">
            Register a new car, upload its DBC and issue an ingest service account.
          </span>
        </button>
      </div>
    </>
  )
}

function VehicleCard({ vehicle }: { vehicle: Vehicle }) {
  const org = useOrg()
  const online = vehicle.nodes.filter((n) => n.health !== 'offline').length

  return (
    <section
      className={cn(
        'flex flex-col overflow-hidden rounded-xl border bg-panel shadow-xs',
        vehicle.status === 'archived' && 'opacity-75',
      )}
    >
      <header className="flex items-start gap-3 px-4 pt-4">
        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex items-baseline gap-2">
            <h2 className="font-display text-3xl leading-none font-bold">{vehicle.name}</h2>
            <span className="text-sm text-muted-foreground">{vehicle.season} season</span>
          </div>
          <VehicleStatus vehicle={vehicle} />
        </div>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon-sm" aria-label={`${vehicle.name} options`}>
              <Ellipsis />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-44">
            <DropdownMenuItem>Edit details</DropdownMenuItem>
            <DropdownMenuItem>Upload DBC</DropdownMenuItem>
            <DropdownMenuItem>{vehicle.status === 'archived' ? 'Unarchive' : 'Archive'}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </header>

      <div className="flex-1 space-y-4 p-4">
        <StatGrid className="grid-cols-4">
          <Stat label="Sessions" value={String(vehicle.sessions)} />
          <Stat label="Laps" value={vehicle.laps.toLocaleString()} />
          <Stat label="Distance" value={vehicle.distance.toLocaleString()} unit="mi" />
          <Stat label="Signals" value={String(vehicle.signals)} />
        </StatGrid>

        <div className="space-y-2">
          <div className="flex items-center justify-between text-xs">
            <span className="text-muted-foreground">Nodes</span>
            <span className="font-mono text-muted-foreground">
              {online}/{vehicle.nodes.length} reporting
            </span>
          </div>
          <ul className="grid grid-cols-2 gap-x-4 gap-y-1.5 sm:grid-cols-4">
            {vehicle.nodes.map((node) => (
              <li key={node.name} className="flex items-center justify-between gap-2 text-sm">
                <span className="truncate">{node.name}</span>
                <NodeHealthLabel value={node.health} compact />
              </li>
            ))}
          </ul>
        </div>
      </div>

      <footer className="flex items-center gap-3 border-t px-4 py-3">
        <span className="font-mono text-[11px] text-muted-foreground">{vehicle.config}</span>
        <Button asChild variant="outline" size="sm" className="ml-auto">
          <Link to="/$org/$vehicle/dashboard" params={{ org: org.slug, vehicle: vehicle.id }}>
            Open
            <ArrowRight />
          </Link>
        </Button>
      </footer>
    </section>
  )
}
