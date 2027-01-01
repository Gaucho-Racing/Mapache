import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RadioTower } from 'lucide-react'
import { DeviceKindIcon } from '@/components/app/device-kind'
import { LiveCamera } from '@/components/app/live-camera'
import { PageHeader } from '@/components/app/page-header'
import { LiveDot } from '@/components/dashboard/status'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { ActivityStatus } from '@/components/ingest/activity-status'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useOrg } from '@/hooks/use-org'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { devicesQuery, type Device, type Vehicle } from '@/lib/core'
import { formatAgo, formatBytes, formatCount } from '@/lib/format'
import { requireFlag } from '@/lib/flags'
import {
  isLive,
  latestAt,
  orgActivityQuery,
  transportOrder,
  transports,
  type StreamActivity,
  type Transport,
} from '@/lib/ingest'

export const Route = createFileRoute('/_app/$org/$vehicle/live')({
  beforeLoad: ({ context }) => requireFlag(context, 'web.debug'),
  component: Live,
})

type Uploader = {
  deviceId: string
  device?: Device
  lastAt: string | null
  transports: Transport[]
  accepted: number
}

function uploaders(streams: StreamActivity[], devices: Device[]): Uploader[] {
  const byDevice = new Map<string, StreamActivity[]>()
  for (const s of streams) byDevice.set(s.device_id, [...(byDevice.get(s.device_id) ?? []), s])
  return [...byDevice.entries()]
    .map(([deviceId, list]) => ({
      deviceId,
      device: devices.find((d) => d.id === deviceId),
      lastAt: latestAt(list),
      transports: transportOrder.filter((t) => list.some((s) => s.transport === t)),
      accepted: list.reduce((sum, s) => sum + s.accepted, 0),
    }))
    .sort((a, b) => (b.lastAt ?? '').localeCompare(a.lastAt ?? ''))
}

function Live() {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const archived = !!vehicle.archived_at
  const activity = useQuery({ ...orgActivityQuery(org.id), enabled: !archived })
  const devices = useQuery({ ...devicesQuery(org.id), enabled: !archived })

  if (archived) return <Archived vehicle={vehicle} />

  const streams = (activity.data?.streams ?? []).filter((s) => s.vehicle_id === vehicle.id && s.device_id)
  const lastAt = latestAt(streams)
  const receiving = isLive(lastAt)
  const sum = (pick: (s: StreamActivity) => number) => streams.reduce((total, s) => total + pick(s), 0)
  const [bytes, bytesUnit] = formatBytes(sum((s) => s.bytes))
  const list = uploaders(streams, devices.data ?? [])

  return (
    <>
      <PageHeader title="Live" scope="vehicle" debug>
        <Badge variant={receiving ? 'live' : 'outline'} className="hidden sm:inline-flex">
          {receiving && <LiveDot className="size-1.5" />}
          {receiving ? 'Receiving' : 'Idle'}
        </Badge>
      </PageHeader>

      <div className="space-y-4 p-4 md:p-6">
        <StatGrid className="grid-cols-2 md:grid-cols-5">
          <Stat label="Last upload" value={lastAt ? formatAgo(lastAt) : '—'} />
          <Stat label="Signals collected" value={formatCount(sum((s) => s.accepted))} hint="last hour" />
          <Stat label="Messages" value={formatCount(sum((s) => s.messages))} hint="last hour" />
          <Stat label="Data received" value={bytes} unit={bytesUnit} hint="last hour" />
          <Stat
            label="With problems"
            value={formatCount(sum((s) => s.flagged + s.refused))}
            hint="messages, last hour"
          />
        </StatGrid>

        <div className="grid gap-4 xl:grid-cols-12">
          <LiveCamera orgId={org.id} vehicleId={vehicle.id} className="xl:col-span-8" />
          <Panel title="Devices" meta="Last hour" className="xl:col-span-4" bodyClassName="px-0 pb-0">
            {list.length === 0 ? (
              <p className="border-t px-4 py-10 text-center text-sm text-muted-foreground">
                {activity.isPending ? 'Loading…' : 'No device has uploaded for this vehicle in the last hour.'}
              </p>
            ) : (
              <ul className="divide-y border-t">
                {list.map((u) => (
                  <li key={u.deviceId} className="relative flex items-center gap-3 px-4 py-2.5">
                    {u.device && <DeviceKindIcon kind={u.device.kind} />}
                    <div className="min-w-0 flex-1">
                      <Link
                        to="/$org/devices/$device"
                        params={{ org: org.slug, device: u.deviceId }}
                        className="block truncate text-sm font-medium outline-none after:absolute after:inset-0"
                      >
                        {u.device?.name ?? 'Unknown device'}
                      </Link>
                      <div className="truncate font-mono text-[11px] text-muted-foreground tabular-nums">
                        {[
                          ...u.transports.map((t) => transports[t].label),
                          `${formatCount(u.accepted)} signals`,
                          u.lastAt && formatAgo(u.lastAt),
                        ]
                          .filter(Boolean)
                          .join(' · ')}
                      </div>
                    </div>
                    <ActivityStatus lastAt={u.lastAt} />
                  </li>
                ))}
              </ul>
            )}
          </Panel>
        </div>
      </div>
    </>
  )
}

function Archived({ vehicle }: { vehicle: Vehicle }) {
  const org = useOrg()
  return (
    <>
      <PageHeader title="Live" scope="vehicle" debug />
      <div className="flex flex-1 items-center justify-center p-6">
        <div className="max-w-sm space-y-4 text-center">
          <div className="mx-auto flex size-12 items-center justify-center rounded-xl border bg-panel">
            <RadioTower className="size-5 text-muted-foreground" />
          </div>
          <div className="space-y-1">
            <h2 className="font-semibold">{vehicle.name} is archived</h2>
            <p className="text-sm text-muted-foreground">
              Archived vehicles don't stream. Their sessions are still available.
            </p>
          </div>
          <Button asChild variant="outline" size="sm">
            <Link to="/$org/$vehicle/sessions" params={{ org: org.slug, vehicle: vehicle.slug }}>
              Browse sessions
            </Link>
          </Button>
        </div>
      </div>
    </>
  )
}
