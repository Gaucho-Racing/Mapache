import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import {
  Activity,
  ArrowRight,
  ChevronRight,
  Database,
  Flag,
  Gauge,
  Pencil,
  Search,
  type LucideIcon,
} from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { VehicleDialog } from '@/components/app/vehicle-dialog'
import { VehicleStatus } from '@/components/app/vehicle-status'
import { Panel } from '@/components/hud/panel'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useAccess, useOrg } from '@/hooks/use-org'
import { ensureVehicle, useCurrentVehicle } from '@/hooks/use-vehicle'
import { displayName, membersQuery, useSetVehicleArchived, useUpdateOrg } from '@/lib/core'
import { formatDate, formatRelative } from '@/lib/format'

export const Route = createFileRoute('/_app/$org/vehicles/$vehicle')({
  beforeLoad: ({ context: { queryClient }, params }) => ensureVehicle(queryClient, params),
  component: VehicleDetails,
})

type VehiclePage = {
  label: string
  description: string
  icon: LucideIcon
  to:
    | '/$org/$vehicle/dashboard'
    | '/$org/$vehicle/live'
    | '/$org/$vehicle/sessions'
    | '/$org/$vehicle/signals'
    | '/$org/$vehicle/queries'
}

const pages: VehiclePage[] = [
  {
    label: 'Dashboard',
    description: 'Timing and key channels from the latest session',
    icon: Gauge,
    to: '/$org/$vehicle/dashboard',
  },
  {
    label: 'Live',
    description: 'Telemetry streamed while the car is running',
    icon: Activity,
    to: '/$org/$vehicle/live',
  },
  {
    label: 'Sessions',
    description: 'Every logged run, with laps and drivers',
    icon: Flag,
    to: '/$org/$vehicle/sessions',
  },
  { label: 'Signals', description: 'Decoded channels, grouped by node', icon: Search, to: '/$org/$vehicle/signals' },
  { label: 'Queries', description: "SQL over this car's telemetry", icon: Database, to: '/$org/$vehicle/queries' },
]

function VehicleDetails() {
  const org = useOrg()
  const access = useAccess(org.id)
  const vehicle = useCurrentVehicle()
  const navigate = useNavigate()
  const members = useQuery(membersQuery(org.id))
  const archive = useSetVehicleArchived(org.id)
  const updateOrg = useUpdateOrg(org.id)
  const [editing, setEditing] = useState(false)
  const [archiving, setArchiving] = useState(false)

  const archived = vehicle.archived_at !== null
  const isDefault = org.default_vehicle_id === vehicle.id
  const manage = access.can('vehicles.manage')
  const canUpdateOrg = access.can('org.update')
  const addedBy = members.data?.find((m) => m.entity_id === vehicle.created_by)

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
      >
        {manage && !archived && (
          <Button variant="outline" size="sm" onClick={() => setEditing(true)}>
            <Pencil />
            Edit
          </Button>
        )}
        <Button asChild size="sm">
          <Link to="/$org/$vehicle/dashboard" params={{ org: org.slug, vehicle: vehicle.slug }}>
            Open dashboard
            <ArrowRight />
          </Link>
        </Button>
      </PageHeader>

      <div className="space-y-6 p-4 md:p-6">
        <section className="space-y-2">
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="font-display text-4xl leading-none font-bold">{vehicle.name}</h1>
            {isDefault && <Badge variant="outline">Default</Badge>}
          </div>
          <VehicleStatus vehicle={vehicle} />
          <p className="max-w-2xl text-sm text-muted-foreground">{vehicle.description || 'No description'}</p>
        </section>

        <div className="grid gap-4 xl:grid-cols-12">
          <Panel title="Telemetry" className="xl:col-span-7" bodyClassName="px-0 pb-0">
            <ul className="divide-y border-t">
              {pages.map((page) => (
                <li key={page.label}>
                  <Link
                    to={page.to}
                    params={{ org: org.slug, vehicle: vehicle.slug }}
                    className="flex items-center gap-3 px-4 py-3 outline-none hover:bg-muted/50 focus-visible:bg-muted/50"
                  >
                    <page.icon className="size-4 text-muted-foreground" />
                    <div className="min-w-0 flex-1">
                      <div className="text-sm font-medium">{page.label}</div>
                      <div className="truncate text-xs text-muted-foreground">{page.description}</div>
                    </div>
                    <ChevronRight className="size-4 text-muted-foreground" />
                  </Link>
                </li>
              ))}
            </ul>
          </Panel>

          <Panel title="Details" className="xl:col-span-5">
            <dl className="divide-y text-sm">
              <Detail label="Slug">
                <span className="font-mono">{vehicle.slug}</span>
              </Detail>
              <Detail label="ID">
                <span className="font-mono text-xs">{vehicle.id}</span>
              </Detail>
              <Detail label="Added">
                {formatDate(vehicle.created_at)}
                {addedBy && ` by ${displayName(addedBy)}`}
              </Detail>
              <Detail label="Last updated">{formatRelative(vehicle.updated_at)}</Detail>
              {vehicle.archived_at && <Detail label="Archived">{formatDate(vehicle.archived_at)}</Detail>}
            </dl>
          </Panel>
        </div>

        {(manage || canUpdateOrg) && (
          <Panel title="Manage" bodyClassName="px-0 pb-0">
            <div className="divide-y border-t">
              {canUpdateOrg && (
                <Setting
                  title="Default vehicle"
                  description={
                    isDefault
                      ? 'Members land on this car after signing in.'
                      : archived
                        ? 'Archived vehicles cannot be the default.'
                        : 'Make this the car members land on after signing in.'
                  }
                >
                  {isDefault ? (
                    <Badge variant="outline">Default</Badge>
                  ) : (
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={archived || updateOrg.isPending}
                      onClick={() => updateOrg.mutate({ default_vehicle_id: vehicle.id })}
                    >
                      Set as default
                    </Button>
                  )}
                </Setting>
              )}
              {manage && (
                <Setting
                  title={archived ? 'Unarchive' : 'Archive'}
                  description={
                    archived
                      ? 'Bring it back to the vehicle switcher and allow edits again.'
                      : 'Hides it from the vehicle switcher and blocks edits. Its data is kept.'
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
                    <Button variant="outline" size="sm" onClick={() => setArchiving(true)}>
                      Archive
                    </Button>
                  )}
                </Setting>
              )}
            </div>
            <FormError error={updateOrg.error ?? archive.error} className="px-4 py-3" />
          </Panel>
        )}
      </div>

      <VehicleDialog
        vehicle={vehicle}
        open={editing}
        onOpenChange={setEditing}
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
        description={
          isDefault
            ? 'It is the default vehicle, so members will land on the newest active car instead. You can unarchive it later.'
            : 'You can unarchive it later. Its data is kept.'
        }
        action="Archive"
        onConfirm={() => archive.mutateAsync({ id: vehicle.id, archived: true })}
      />
    </>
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

function Setting({ title, description, children }: { title: string; description: string; children: ReactNode }) {
  return (
    <div className="flex items-center gap-4 px-4 py-3">
      <div className="min-w-0 flex-1">
        <div className="text-sm font-medium">{title}</div>
        <div className="text-xs text-muted-foreground">{description}</div>
      </div>
      {children}
    </div>
  )
}
