import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { ChevronRight, Network, Plus } from 'lucide-react'
import { useState } from 'react'
import { CANDatabaseDialog } from '@/components/can/database-dialog'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { Panel } from '@/components/hud/panel'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useAccess, useOrg } from '@/hooks/use-org'
import { useVehicles } from '@/hooks/use-vehicle'
import { canDatabasesQuery } from '@/lib/can'
import { formatCount, formatRelative } from '@/lib/format'

export const Route = createFileRoute('/_app/$org/can-databases/')({
  component: CANDatabases,
})

function CANDatabases() {
  const org = useOrg()
  const access = useAccess(org.id)
  const vehicles = useVehicles()
  const navigate = useNavigate()
  const databases = useQuery(canDatabasesQuery(org.id))
  const manage = access.can('can.manage')
  const [creating, setCreating] = useState(false)
  const list = databases.data ?? []

  return (
    <>
      <PageHeader title="CAN Databases" scope="org">
        {manage && (
          <Button size="sm" onClick={() => setCreating(true)}>
            <Plus />
            New database
          </Button>
        )}
      </PageHeader>

      <div className="p-4 md:p-6">
        {databases.data && list.length === 0 ? (
          <div className="flex flex-col items-center gap-3 px-4 py-24 text-center">
            <span className="flex size-10 items-center justify-center rounded-lg border bg-panel text-muted-foreground">
              <Network className="size-4" />
            </span>
            <h2 className="font-medium">No CAN Databases yet</h2>
            <p className="max-w-sm text-sm text-muted-foreground">
              {manage
                ? 'Upload the DBC files that describe your cars’ CAN buses, then choose which version each vehicle uses.'
                : 'Ask an admin of this organization to upload one.'}
            </p>
            {manage && (
              <Button size="sm" onClick={() => setCreating(true)}>
                <Plus />
                New database
              </Button>
            )}
          </div>
        ) : (
          <Panel title="CAN Databases" meta={databases.data && `${list.length} total`} bodyClassName="px-0 pb-0">
            <FormError error={databases.error} className="px-4 pb-3" />
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Database</TableHead>
                  <TableHead>Latest version</TableHead>
                  <TableHead className="text-right">Messages</TableHead>
                  <TableHead className="text-right">Signals</TableHead>
                  <TableHead>Vehicles</TableHead>
                  <TableHead>Updated</TableHead>
                  <TableHead className="w-10" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {list.map((d) => (
                  <TableRow
                    key={d.id}
                    className="relative cursor-pointer has-[a:focus-visible]:ring-[3px] has-[a:focus-visible]:ring-ring/50 has-[a:focus-visible]:ring-inset"
                  >
                    <TableCell>
                      <Link
                        to="/$org/can-databases/$database"
                        params={{ org: org.slug, database: d.id }}
                        className="font-medium outline-none after:absolute after:inset-0"
                      >
                        {d.name}
                      </Link>
                      <div className="max-w-80 truncate text-xs text-muted-foreground">
                        {d.description || 'No description'}
                      </div>
                    </TableCell>
                    <TableCell>
                      {d.latest_version ? (
                        <>
                          <span className="font-mono text-xs">v{d.latest_version.number}</span>
                          <span className="ml-2 font-mono text-xs text-muted-foreground">
                            {d.latest_version.filename}
                          </span>
                        </>
                      ) : (
                        <span className="text-muted-foreground">None uploaded</span>
                      )}
                    </TableCell>
                    <TableCell className="text-right font-mono text-xs tabular-nums">
                      {d.latest_version ? formatCount(d.latest_version.message_count) : '—'}
                    </TableCell>
                    <TableCell className="text-right font-mono text-xs tabular-nums">
                      {d.latest_version ? formatCount(d.latest_version.signal_count) : '—'}
                    </TableCell>
                    <TableCell>
                      {d.vehicle_ids.length === 0 ? (
                        <span className="text-muted-foreground">None</span>
                      ) : (
                        <div className="flex flex-wrap gap-1">
                          {d.vehicle_ids.map((id) => {
                            const vehicle = vehicles.find((v) => v.id === id)
                            return vehicle ? (
                              <Link
                                key={id}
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
                    <TableCell className="text-muted-foreground">{formatRelative(d.updated_at)}</TableCell>
                    <TableCell>
                      <ChevronRight className="size-4 text-muted-foreground" />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Panel>
        )}
      </div>

      <CANDatabaseDialog
        orgID={org.id}
        open={creating}
        onOpenChange={setCreating}
        onSaved={(d) =>
          void navigate({ to: '/$org/can-databases/$database', params: { org: org.slug, database: d.id } })
        }
      />
    </>
  )
}
