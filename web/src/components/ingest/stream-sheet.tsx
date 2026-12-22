import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ArrowUpRight } from 'lucide-react'
import type { ReactNode } from 'react'
import { DeviceKindIcon } from '@/components/app/device-kind'
import { FormError } from '@/components/app/form'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { ActivityCharts } from '@/components/ingest/activity-charts'
import { ProblemList } from '@/components/ingest/problems'
import { StreamStatus } from '@/components/ingest/stream-status'
import { deviceName, lastSeen, vehicleName, type StreamRow } from '@/lib/ingest-streams'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useOrg } from '@/hooks/use-org'
import { formatBytes, formatCompact, formatDate } from '@/lib/format'
import { problemsQuery, transports, type Activity, type ActivityRange } from '@/lib/ingest'

export function StreamSheet({
  row,
  activity,
  range,
  onOpenChange,
}: {
  row: StreamRow | undefined
  activity: Activity | undefined
  range: ActivityRange
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Sheet open={row !== undefined} onOpenChange={onOpenChange}>
      <SheetContent className="w-full gap-0 overflow-y-auto sm:max-w-xl">
        {row && <StreamDetails row={row} activity={activity} range={range} />}
      </SheetContent>
    </Sheet>
  )
}

function StreamDetails({ row, activity, range }: { row: StreamRow; activity?: Activity; range: ActivityRange }) {
  const org = useOrg()
  const a = row.activity
  const problems = useQuery({
    ...problemsQuery(
      org.id,
      range,
      { vehicle_id: row.vehicleID, device_id: row.deviceID, transport: row.transport ?? undefined },
      20,
    ),
    enabled: row.transport !== null,
  })
  const [bytes, bytesUnit] = formatBytes(a?.bytes ?? 0)
  const keyID = row.connection?.key.id

  return (
    <>
      <SheetHeader className="border-b pr-12">
        <div className="flex items-center gap-3">
          {row.device && <DeviceKindIcon kind={row.device.kind} />}
          <div className="min-w-0">
            <SheetTitle className="truncate">
              {deviceName(row)} <span className="text-muted-foreground">→</span> {vehicleName(row)}
            </SheetTitle>
            <SheetDescription className="flex items-center gap-2">
              {row.transport && <Badge variant="outline">{transports[row.transport].label}</Badge>}
              <StreamStatus row={row} />
            </SheetDescription>
          </div>
        </div>
      </SheetHeader>

      <div className="space-y-4 p-4">
        <StatGrid className="grid-cols-2 sm:grid-cols-4">
          <Stat
            label="Signals stored"
            value={formatCompact(a?.accepted ?? 0)}
            hint={`${formatCompact(a?.rejected ?? 0)} rejected`}
          />
          <Stat
            label="Messages"
            value={formatCompact(a?.messages ?? 0)}
            hint={`${formatCompact(a?.refused ?? 0)} refused`}
          />
          <Stat label="With problems" value={formatCompact(a?.flagged ?? 0)} />
          <Stat
            label="Data received"
            value={bytes}
            unit={bytesUnit}
            hint={`Last seen ${lastSeen(row).toLowerCase()}`}
          />
        </StatGrid>

        {activity && a && (
          <Panel title="Throughput" className="bg-background">
            <ActivityCharts activity={activity} streams={[a]} />
          </Panel>
        )}

        {row.transport && (
          <Panel
            title="Recent problems"
            meta={problems.data && `${problems.data.length}${problems.data.length === 20 ? '+' : ''}`}
            bodyClassName="px-0 pb-0"
            className="bg-background"
          >
            <FormError error={problems.error} className="px-4 pb-3" />
            {problems.data && <ProblemList problems={problems.data} empty="No problems in this range." />}
          </Panel>
        )}

        <Panel title="Connection" className="bg-background" bodyClassName="px-0 pb-0">
          {row.connection ? (
            <dl className="divide-y border-t text-sm">
              <Detail label="Upload key">
                <span className="font-mono text-xs">{keyID}</span>
              </Detail>
              <Detail label="Connected">{formatDate(row.connection.created_at)}</Detail>
              {row.device?.disabled_at && <Detail label="Device">Disabled, so its keys are refused</Detail>}
              {row.vehicle?.archived_at && <Detail label="Vehicle">Archived, so uploads are refused</Detail>}
              {keyID && <Endpoints keyID={keyID} />}
            </dl>
          ) : (
            <p className="border-t px-4 py-3 text-sm text-muted-foreground">
              This device is no longer connected to {vehicleName(row)}.
            </p>
          )}
          {row.vehicle && (
            <div className="border-t px-4 py-3">
              <Button asChild variant="outline" size="sm">
                <Link to="/$org/vehicles/$vehicle" params={{ org: org.slug, vehicle: row.vehicle.slug }}>
                  Manage on {row.vehicle.name}
                  <ArrowUpRight />
                </Link>
              </Button>
            </div>
          )}
        </Panel>
      </div>
    </>
  )
}

function Endpoints({ keyID }: { keyID: string }) {
  return (
    <>
      <Detail label="HTTP">
        <span className="font-mono text-xs">POST /api/ingest/signals</span>
      </Detail>
      <Detail label="MQTT">
        <div className="space-y-0.5 font-mono text-xs">
          <div>ingest/{keyID}/signals</div>
          <div className="text-muted-foreground">ingest/{keyID}/errors</div>
        </div>
      </Detail>
      <Detail
        label={
          <span className="inline-flex items-center gap-1.5">
            Kafka <Badge variant="outline">Beta</Badge>
          </span>
        }
      >
        <div className="space-y-0.5 font-mono text-xs">
          <div>ingest.{keyID}.signals</div>
          <div className="text-muted-foreground">ingest.{keyID}.errors</div>
        </div>
      </Detail>
    </>
  )
}

function Detail({ label, children }: { label: ReactNode; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[7rem_1fr] items-baseline gap-3 px-4 py-2.5">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="min-w-0 break-all">{children}</dd>
    </div>
  )
}
