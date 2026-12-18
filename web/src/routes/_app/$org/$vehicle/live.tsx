import { createFileRoute, Link } from '@tanstack/react-router'
import { Pause, Play, RadioTower } from 'lucide-react'
import { useEffect, useState } from 'react'
import { PageHeader } from '@/components/app/page-header'
import { NodeHealthLabel } from '@/components/app/vehicle-status'
import { formatClock } from '@/components/charts/scale'
import { Sparkline } from '@/components/charts/sparkline'
import { LiveDot } from '@/components/dashboard/status'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useOrg } from '@/hooks/use-org'
import { isLive, useCurrentVehicle, useTelemetry } from '@/hooks/use-vehicle'
import { cn } from '@/lib/utils'
import { FRAME_SECONDS, channels, frame, link, nodeDetail } from '@/mocks/live'
import type { Vehicle } from '@/lib/core'

export const Route = createFileRoute('/_app/$org/$vehicle/live')({
  component: Live,
})

const TICK_MS = 250
const SESSION_START = 1834
const WINDOW = 120
const STREAM_ROWS = 18

function Live() {
  const vehicle = useCurrentVehicle()
  const telemetry = useTelemetry(vehicle)
  const live = isLive(vehicle)
  const [paused, setPaused] = useState(false)
  const [tick, setTick] = useState(0)

  useEffect(() => {
    if (paused || !live) return
    const id = setInterval(() => setTick((t) => t + 1), TICK_MS)
    return () => clearInterval(id)
  }, [paused, live])

  if (!live || !telemetry) return <Offline vehicle={vehicle} lastSeen={telemetry?.lastSeen} />

  const now = SESSION_START + (tick * TICK_MS) / 1000
  const newestFrame = Math.floor(now / FRAME_SECONDS)
  const frames = Array.from({ length: STREAM_ROWS }, (_, i) => frame(newestFrame - i))

  return (
    <>
      <PageHeader title="Live" scope="vehicle">
        <Badge variant={paused ? 'outline' : 'live'} className="hidden sm:inline-flex">
          {paused ? <Pause /> : <LiveDot className="size-1.5" />}
          {paused ? 'Paused' : 'Streaming'}
        </Badge>
        <span className="hidden font-mono text-xs text-muted-foreground tabular-nums md:inline">
          T+{formatClock(now)}
        </span>
        <Button variant="outline" size="sm" onClick={() => setPaused((p) => !p)}>
          {paused ? <Play /> : <Pause />}
          {paused ? 'Resume' : 'Pause'}
        </Button>
      </PageHeader>

      <div className="space-y-4 p-4 md:p-6">
        <StatGrid className="grid-cols-2 md:grid-cols-3 xl:grid-cols-6">
          <Stat label="Link" value={link.transport} hint={`${link.carrier} · ${link.rssi} dBm`} />
          <Stat label="Latency" value={String(link.latency + Math.round(Math.sin(tick) * 6))} unit="ms" hint="p50" />
          <Stat label="Packet loss" value={link.loss.toFixed(1)} unit="%" hint="last 60 s" />
          <Stat label="Throughput" value={String(link.throughput + (tick % 7))} unit="kB/s" hint="uplink" />
          <Stat label="Frames" value={(1240 + (tick % 11) * 3).toLocaleString()} unit="/s" hint="all nodes" />
          <Stat label="Connected" value={formatClock(now - 112)} hint="since reconnect" />
        </StatGrid>

        <div className="grid gap-4 xl:grid-cols-12">
          <Panel title="Pinned channels" meta="Last 30 s" className="xl:col-span-8">
            <div className="grid h-full auto-rows-fr gap-px overflow-hidden rounded-lg border bg-border sm:grid-cols-2 lg:grid-cols-4">
              {channels.map((channel) => {
                const values = Array.from({ length: WINDOW }, (_, i) =>
                  channel.at(now - ((WINDOW - 1 - i) * TICK_MS) / 1000),
                )
                const current = values[values.length - 1]
                return (
                  <div key={channel.key} className="flex flex-col gap-2 bg-panel p-3">
                    <div className="flex items-baseline justify-between gap-2">
                      <span className="truncate text-xs text-muted-foreground">{channel.label}</span>
                      <span className="font-mono text-[10px] text-subtle-foreground">{channel.node}</span>
                    </div>
                    <div className="font-display text-2xl font-semibold tabular-nums">
                      {current.toFixed(channel.decimals)}
                      <span className="ml-1 font-mono text-[10px] font-normal text-muted-foreground">
                        {channel.unit}
                      </span>
                    </div>
                    <Sparkline values={values} domain={channel.domain} className="min-h-10 w-full flex-1" />
                    <div className="flex justify-between font-mono text-[10px] text-subtle-foreground tabular-nums">
                      <span>min {Math.min(...values).toFixed(channel.decimals)}</span>
                      <span>max {Math.max(...values).toFixed(channel.decimals)}</span>
                    </div>
                  </div>
                )
              })}
            </div>
          </Panel>

          <Panel
            title="Nodes"
            meta={`${telemetry.nodes.length} on bus`}
            className="xl:col-span-4"
            bodyClassName="px-0 pb-0"
          >
            <ul className="divide-y border-t">
              {telemetry.nodes.map((node) => {
                const detail = nodeDetail[node.name]
                return (
                  <li key={node.name} className="flex items-center gap-3 px-4 py-2.5">
                    <div className="min-w-0 flex-1">
                      <div className="text-sm font-medium">{node.name}</div>
                      {detail.note && node.health !== 'online' && (
                        <div className="truncate text-xs text-muted-foreground">{detail.note}</div>
                      )}
                    </div>
                    <span className="font-mono text-[11px] text-muted-foreground tabular-nums">{detail.rate} Hz</span>
                    <NodeHealthLabel value={node.health} className="w-24 justify-end" />
                  </li>
                )
              })}
            </ul>
          </Panel>
        </div>

        <Panel
          title="Frame stream"
          channel="CAN · decoded"
          meta={paused ? 'Paused' : 'Newest first'}
          bodyClassName="px-0 pb-0"
        >
          <div className="overflow-x-auto border-t">
            <table className="w-full font-mono text-xs tabular-nums">
              <tbody>
                {frames.map((f, i) => (
                  <tr key={f.index} className={cn('border-b last:border-0', i === 0 && !paused && 'bg-hud/5')}>
                    <td className="w-24 px-4 py-1.5 text-subtle-foreground">
                      T+{formatClock(f.t)}.
                      {Math.floor((f.t % 1) * 100)
                        .toString()
                        .padStart(2, '0')}
                    </td>
                    <td className="w-24 px-4 py-1.5 text-muted-foreground">{f.node}</td>
                    <td className="w-20 px-4 py-1.5 text-muted-foreground">{f.id}</td>
                    <td className="px-4 py-1.5">{f.signal}</td>
                    <td className="px-4 py-1.5 text-right font-semibold">
                      {f.value}
                      <span className="ml-1 font-normal text-muted-foreground">{f.unit}</span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Panel>
      </div>
    </>
  )
}

function Offline({ vehicle, lastSeen }: { vehicle: Vehicle; lastSeen?: string }) {
  const org = useOrg()
  return (
    <>
      <PageHeader title="Live" scope="vehicle" />
      <div className="flex flex-1 items-center justify-center p-6">
        <div className="max-w-sm space-y-4 text-center">
          <div className="mx-auto flex size-12 items-center justify-center rounded-xl border bg-panel">
            <RadioTower className="size-5 text-muted-foreground" />
          </div>
          <div className="space-y-1">
            <h2 className="font-semibold">{vehicle.name} isn't transmitting</h2>
            <p className="text-sm text-muted-foreground">
              {vehicle.archived_at
                ? `${vehicle.name} is archived. Its sessions are still available.`
                : `${lastSeen ? `Last seen ${lastSeen}` : 'No data yet'}. This page starts streaming as soon as the car's uplink connects.`}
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
