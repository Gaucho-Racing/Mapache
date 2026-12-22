import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Check, ChevronDown, Radio } from 'lucide-react'
import { useMemo } from 'react'
import { DeviceKindIcon } from '@/components/app/device-kind'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { Sparkline } from '@/components/charts/sparkline'
import { StatusIcon } from '@/components/dashboard/status'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { ActivityCharts } from '@/components/ingest/activity-charts'
import { ProblemList } from '@/components/ingest/problems'
import { StreamSheet } from '@/components/ingest/stream-sheet'
import { StreamStatus } from '@/components/ingest/stream-status'
import { buildStreams, deviceName, isLive, lastSeen, vehicleName, type StreamRow } from '@/lib/ingest-streams'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useOrg } from '@/hooks/use-org'
import { useVehicles } from '@/hooks/use-vehicle'
import { devicesQuery } from '@/lib/core'
import { formatBytes, formatCompact } from '@/lib/format'
import {
  activityQuery,
  activityRanges,
  problemsQuery,
  transportOrder,
  transports,
  type ActivityRange,
  type Transport,
} from '@/lib/ingest'

type IngestSearch = { range?: ActivityRange; vehicle?: string; transport?: Transport; stream?: string }

export const Route = createFileRoute('/_app/$org/ingest')({
  validateSearch: (search: Record<string, unknown>): IngestSearch => ({
    range: activityRanges.find((r) => r.value === search.range)?.value,
    vehicle: typeof search.vehicle === 'string' ? search.vehicle : undefined,
    transport: transportOrder.find((t) => t === search.transport),
    stream: typeof search.stream === 'string' ? search.stream : undefined,
  }),
  component: Ingest,
})

function Ingest() {
  const org = useOrg()
  const vehicles = useVehicles()
  const search = Route.useSearch()
  const navigate = useNavigate({ from: Route.fullPath })
  const range = search.range ?? '24h'
  const setSearch = (next: Partial<IngestSearch>) =>
    navigate({ search: (prev) => ({ ...prev, ...next }), replace: true })

  const activity = useQuery(activityQuery(org.id, range))
  const devices = useQuery(devicesQuery(org.id))
  const problems = useQuery(
    problemsQuery(org.id, range, { vehicle_id: search.vehicle, transport: search.transport }, 20),
  )

  const rows = useMemo(
    () => buildStreams(activity.data?.streams ?? [], devices.data ?? [], vehicles),
    [activity.data, devices.data, vehicles],
  )
  const visible = rows
    .filter((r) => !search.vehicle || r.vehicleID === search.vehicle)
    .filter((r) => !search.transport || r.transport === search.transport)
    .sort(
      (a, b) =>
        Number(isLive(b)) - Number(isLive(a)) ||
        (b.activity?.last_at ?? '').localeCompare(a.activity?.last_at ?? '') ||
        deviceName(a).localeCompare(deviceName(b)),
    )
  const visibleActivity = visible.flatMap((r) => (r.activity ? [r.activity] : []))
  const selected = rows.find((r) => r.id === search.stream)
  const total = (pick: (a: NonNullable<StreamRow['activity']>) => number) =>
    visibleActivity.reduce((sum, a) => sum + pick(a), 0)

  const messages = total((a) => a.messages)
  const flagged = total((a) => a.flagged)
  const [bytes, bytesUnit] = formatBytes(total((a) => a.bytes))
  const rangeLabel = activityRanges.find((r) => r.value === range)!.label
  const vehicleLabel = (id: string) => vehicles.find((v) => v.id === id)?.name ?? id
  const describe = (p: { device_id: string; vehicle_id: string }) => {
    const device = devices.data?.find((d) => d.id === p.device_id)
    return `${device?.name ?? p.device_id} → ${vehicleLabel(p.vehicle_id)}`
  }

  const loaded = activity.data && devices.data
  if (loaded && rows.length === 0) {
    return (
      <>
        <PageHeader title="Ingest" scope="org" />
        <div className="flex flex-col items-center gap-3 px-4 py-24 text-center">
          <span className="flex size-10 items-center justify-center rounded-lg border bg-panel text-muted-foreground">
            <Radio className="size-4" />
          </span>
          <h2 className="font-medium">Nothing is uploading yet</h2>
          <p className="max-w-sm text-sm text-muted-foreground">
            Each device connected to a vehicle shows up here once it uploads over HTTP, MQTT or Kafka.
          </p>
          <Button asChild size="sm" variant="outline">
            <Link to="/$org/devices" params={{ org: org.slug }}>
              Go to devices
            </Link>
          </Button>
        </div>
      </>
    )
  }

  return (
    <>
      <PageHeader title="Ingest" scope="org" />

      <div className="space-y-4 p-4 md:p-6">
        <div className="flex flex-wrap items-center gap-2">
          <Choice
            value={range}
            options={activityRanges.map((r) => ({ value: r.value, label: r.label }))}
            onChange={(value) => setSearch({ range: value ?? undefined })}
          />
          <Choice
            label="Vehicle"
            value={search.vehicle ?? null}
            options={vehicles.map((v) => ({ value: v.id, label: v.name }))}
            onChange={(value) => setSearch({ vehicle: value ?? undefined })}
          />
          <Choice
            label="Transport"
            value={search.transport ?? null}
            options={transportOrder.map((t) => ({ value: t, label: transports[t].label }))}
            onChange={(value) => setSearch({ transport: value ?? undefined })}
          />
        </div>

        <FormError error={activity.error ?? devices.error} />

        <StatGrid className="grid-cols-2 md:grid-cols-3 xl:grid-cols-5">
          <Stat
            label="Signals stored"
            value={formatCompact(total((a) => a.accepted))}
            hint={`${formatCompact(total((a) => a.rejected))} rejected`}
            size="lg"
          />
          <Stat
            label="Messages"
            value={formatCompact(messages)}
            hint={`${formatCompact(total((a) => a.refused))} refused`}
            size="lg"
          />
          <Stat
            label="With problems"
            value={formatCompact(flagged)}
            hint={
              messages > 0
                ? `${((flagged / messages) * 100).toFixed(flagged / messages < 0.1 ? 1 : 0)}% of messages`
                : '—'
            }
            size="lg"
          />
          <Stat label="Data received" value={bytes} unit={bytesUnit} hint={rangeLabel.toLowerCase()} size="lg" />
          <Stat
            label="Live streams"
            value={String(visible.filter((r) => isLive(r)).length)}
            hint={`of ${visible.length}`}
            size="lg"
          />
        </StatGrid>

        <div className="grid items-start gap-4 xl:grid-cols-12">
          <Panel title="Throughput" meta={rangeLabel} className="xl:col-span-8">
            {activity.data ? (
              <ActivityCharts activity={activity.data} streams={visibleActivity} />
            ) : (
              <div className="h-[340px]" />
            )}
          </Panel>
          <Panel
            title="Recent problems"
            meta={problems.data && `${problems.data.length}${problems.data.length === 20 ? '+' : ''}`}
            className="xl:col-span-4"
            bodyClassName="px-0 pb-0 max-h-[400px] overflow-y-auto"
          >
            <FormError error={problems.error} className="px-4 pb-3" />
            {problems.data && (
              <ProblemList problems={problems.data} describe={describe} empty="No problems in this range." />
            )}
          </Panel>
        </div>

        <Panel title="Streams" meta={loaded && `${visible.length} shown`} bodyClassName="px-0 pb-0">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Device</TableHead>
                <TableHead>Transport</TableHead>
                <TableHead>Status</TableHead>
                <TableHead>Last seen</TableHead>
                <TableHead className="text-right">Messages</TableHead>
                <TableHead className="text-right">Signals stored</TableHead>
                <TableHead className="text-right">Problems</TableHead>
                <TableHead className="text-right">Data</TableHead>
                <TableHead className="w-32">Trend</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {visible.map((row) => (
                <StreamTableRow key={row.id} row={row} onSelect={() => setSearch({ stream: row.id })} />
              ))}
            </TableBody>
          </Table>
        </Panel>
      </div>

      <StreamSheet
        row={selected}
        activity={activity.data}
        range={range}
        onOpenChange={(open) => !open && setSearch({ stream: undefined })}
      />
    </>
  )
}

function StreamTableRow({ row, onSelect }: { row: StreamRow; onSelect: () => void }) {
  const a = row.activity
  const [bytes, unit] = formatBytes(a?.bytes ?? 0)
  return (
    <TableRow
      className="cursor-pointer"
      tabIndex={0}
      onClick={onSelect}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault()
          onSelect()
        }
      }}
    >
      <TableCell>
        <div className="flex items-center gap-3">
          {row.device && <DeviceKindIcon kind={row.device.kind} />}
          <div className="min-w-0">
            <div className="flex items-center gap-2 font-medium">
              {deviceName(row)}
              {row.device?.disabled_at && <Badge variant="outline">Disabled</Badge>}
              {!row.connection && <Badge variant="outline">Disconnected</Badge>}
            </div>
            <div className="text-xs text-muted-foreground">
              {vehicleName(row)}
              {row.vehicle?.archived_at && ' · archived'}
            </div>
          </div>
        </div>
      </TableCell>
      <TableCell>
        {row.transport ? (
          <span className="inline-flex items-center gap-1.5 text-xs">
            <span className="size-2 rounded-full" style={{ background: transports[row.transport].color }} />
            {transports[row.transport].label}
          </span>
        ) : (
          <span className="text-xs text-muted-foreground">—</span>
        )}
      </TableCell>
      <TableCell>
        <StreamStatus row={row} />
      </TableCell>
      <TableCell className="font-mono text-xs text-muted-foreground tabular-nums">{lastSeen(row)}</TableCell>
      <TableCell className="text-right font-mono text-xs tabular-nums">{a ? formatCompact(a.messages) : '—'}</TableCell>
      <TableCell className="text-right font-mono text-xs tabular-nums">{a ? formatCompact(a.accepted) : '—'}</TableCell>
      <TableCell className="text-right font-mono text-xs tabular-nums">
        {a && a.flagged > 0 ? (
          <span className="inline-flex items-center gap-1.5">
            <StatusIcon severity="warning" className="size-3.5" />
            {formatCompact(a.flagged)}
          </span>
        ) : a ? (
          '0'
        ) : (
          '—'
        )}
      </TableCell>
      <TableCell className="text-right font-mono text-xs text-muted-foreground tabular-nums">
        {a ? `${bytes} ${unit}` : '—'}
      </TableCell>
      <TableCell>
        {a && a.accepted_series.some((v) => v > 0) ? (
          <Sparkline
            values={a.accepted_series}
            domain={[0, Math.max(...a.accepted_series)]}
            color={transports[a.transport].color}
            className="h-6 w-28"
          />
        ) : (
          <div className="h-px w-28 bg-border" />
        )}
      </TableCell>
    </TableRow>
  )
}

function Choice<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label?: string
  value: T | null
  options: { value: T; label: string }[]
  onChange: (value: T | null) => void
}) {
  const current = options.find((o) => o.value === value)
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm">
          {label && <span className={current ? 'text-muted-foreground' : undefined}>{label}</span>}
          {current && <span>{current.label}</span>}
          <ChevronDown className="text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-48">
        {label && (
          <DropdownMenuItem onSelect={() => onChange(null)}>
            <span className="flex-1">All</span>
            {value === null && <Check className="stroke-3" />}
          </DropdownMenuItem>
        )}
        {options.map((o) => (
          <DropdownMenuItem key={o.value} onSelect={() => onChange(o.value)}>
            <span className="flex-1">{o.label}</span>
            {o.value === value && <Check className="stroke-3" />}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
