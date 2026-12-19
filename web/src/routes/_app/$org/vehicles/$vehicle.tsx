import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Pencil } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { DevicesPanel } from '@/components/app/devices-panel'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { VehicleDialog } from '@/components/app/vehicle-dialog'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useAccess, useOrg } from '@/hooks/use-org'
import { ensureVehicle, useCurrentVehicle } from '@/hooks/use-vehicle'
import { displayName, membersQuery, useSetVehicleArchived } from '@/lib/core'
import { formatDate, formatRelative } from '@/lib/format'
import { cn } from '@/lib/utils'
import { vehicleStats } from '@/mocks/vehicle-stats'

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
  const archive = useSetVehicleArchived(org.id)
  const [editing, setEditing] = useState(false)
  const [archiving, setArchiving] = useState(false)

  const archived = vehicle.archived_at !== null
  const manage = access.can('vehicles.manage')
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
      >
        {manage && !archived && (
          <Button variant="outline" size="sm" onClick={() => setEditing(true)}>
            <Pencil />
            Edit
          </Button>
        )}
      </PageHeader>

      <div className="space-y-6 p-4 md:p-6">
        <section className="space-y-2">
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="font-display text-4xl leading-none font-bold">{vehicle.name}</h1>
            {archived && <Badge variant="outline">Archived</Badge>}
          </div>
          <p className="max-w-2xl text-sm text-muted-foreground">{vehicle.description || 'No description'}</p>
        </section>

        <StatGrid className="grid-cols-2 md:grid-cols-3 xl:grid-cols-6">
          {vehicleStats.map((stat) => (
            <Stat key={stat.label} label={stat.label} value={stat.value} unit={stat.unit} hint={stat.hint} size="lg" />
          ))}
        </StatGrid>

        <div className="grid items-start gap-4 xl:grid-cols-12">
          <Panel title="Details" className={cn(manage ? 'xl:col-span-7' : 'xl:col-span-12')}>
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

          {manage && (
            <Panel title="Manage" className="xl:col-span-5" bodyClassName="px-0 pb-0">
              <div className="divide-y border-t">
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
              </div>
              <FormError error={archive.error} className="px-4 py-3" />
            </Panel>
          )}
        </div>

        <DevicesPanel org={org} vehicle={vehicle} manage={access.can('devices.manage')} />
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
        description="You can unarchive it later. Its data is kept."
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
