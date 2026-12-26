import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { ChevronLeft, ChevronRight, Ellipsis, Pencil, Scissors, Combine } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { PageHeader } from '@/components/app/page-header'
import { LineChart } from '@/components/charts/line-chart'
import { tickFormat, timeTicks } from '@/components/charts/scale'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { RouteMap, type RoutePoint } from '@/components/sessions/route-map'
import { SessionVideo } from '@/components/sessions/session-video'
import { MergeDialog, SessionDialog, SplitDialog } from '@/components/sessions/session-dialogs'
import { Timeline, type TimelineSpan } from '@/components/sessions/timeline'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { useAccess, useOrg } from '@/hooks/use-org'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { ApiError } from '@/lib/api'
import { formatDuration } from '@/lib/format'
import {
  sessionNeighborsQuery,
  sessionQuery,
  sessionSeconds,
  sessionTimes,
  sessionTitle,
  useDismissSession,
  useResetSession,
  type VehicleSession,
} from '@/lib/sessions'
import { seriesQuery, universal, type SeriesResult } from '@/lib/signals'
import { useUnits } from '@/lib/units'
import { cn } from '@/lib/utils'
import { videosBetweenQuery, videoSpan } from '@/lib/media'

export const Route = createFileRoute('/_app/$org/$vehicle/sessions/$session')({
  component: SessionPage,
})

const minute = 60_000
const targetBuckets = 3000

const clockFormat = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit', second: '2-digit' })
const dayFormat = new Intl.DateTimeFormat(undefined, { weekday: 'short', month: 'short', day: 'numeric' })

function SessionPage() {
  const { session: id } = Route.useParams()
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const query = useQuery(sessionQuery(org.id, vehicle.id, id))

  const parent = (
    <Link
      to="/$org/$vehicle/sessions"
      params={{ org: org.slug, vehicle: vehicle.slug }}
      className="text-muted-foreground hover:text-foreground"
    >
      Sessions
    </Link>
  )

  if (!query.data) {
    const missing = query.error instanceof ApiError && query.error.status === 404
    return (
      <>
        <PageHeader title={missing ? 'Not found' : 'Session'} scope="vehicle" parent={parent} />
        <div className="p-4 text-sm text-muted-foreground md:p-6">
          {query.isPending
            ? 'Loading session…'
            : missing
              ? 'This session no longer exists.'
              : 'Couldn’t load this session.'}
        </div>
      </>
    )
  }
  return <SessionDetails key={query.data.id} session={query.data} parent={parent} />
}

function SessionDetails({ session, parent }: { session: VehicleSession; parent: React.ReactNode }) {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const access = useAccess(org.id)
  const navigate = useNavigate()
  const manage = access.can('sessions.manage') && vehicle.archived_at === null
  const scope = { orgId: org.id, vehicleId: vehicle.id }
  const removed = session.dismissed_at !== null
  const units = useUnits()
  const speedUnit = units.speed(0).unit
  const altitudeUnit = units.altitude(0).unit

  const neighbors = useQuery(sessionNeighborsQuery(org.id, vehicle.id, session.id))
  const previous = neighbors.data?.previous ?? null
  const next = neighbors.data?.next ?? null

  const start = Date.parse(session.started_at)
  const end = Date.parse(session.ended_at)
  const pad = Math.min(15 * minute, Math.max(minute, (end - start) * 0.2))
  const bucketMs = Math.max(1, Math.ceil((end - start + 2 * pad) / 1000 / targetBuckets)) * 1000
  const from = Math.floor((start - pad) / bucketMs) * bucketMs
  const to = Math.ceil((end + pad) / bucketMs) * bucketMs
  const series = useQuery(
    seriesQuery(org.id, vehicle.id, {
      names: [universal.latitude, universal.longitude, universal.speed, universal.altitude, universal.heading],
      from: new Date(from).toISOString(),
      to: new Date(to).toISOString(),
      bucket: `${bucketMs / 1000}s`,
    }),
  )
  const data = useMemo(
    () => grid(series.data, from, to, bucketMs, start, end),
    [series.data, from, to, bucketMs, start, end],
  )

  const videos = useQuery(
    videosBetweenQuery(org.id, vehicle.id, new Date(from).toISOString(), new Date(to).toISOString()),
  )
  const footage = videos.data ?? []
  const [cursor, setCursor] = useState(() => Math.round((start - from) / bucketMs))
  const seekTo = useCallback(
    (ms: number) => setCursor(Math.min(data.x.length - 1, Math.max(0, Math.round((ms - from) / bucketMs)))),
    [data.x.length, from, bucketMs],
  )
  const [editing, setEditing] = useState(false)
  const [splitting, setSplitting] = useState(false)
  const [merging, setMerging] = useState(false)
  const [dismissing, setDismissing] = useState(false)
  const dismiss = useDismissSession(org.id, vehicle.id)
  const reset = useResetSession(org.id, vehicle.id)

  const goTo = (target: VehicleSession) =>
    void navigate({
      to: '/$org/$vehicle/sessions/$session',
      params: { org: org.slug, vehicle: vehicle.slug, session: target.id },
    })

  const others: TimelineSpan[] = [previous, next]
    .filter((s): s is VehicleSession => s !== null)
    .map((s) => ({ id: s.id, label: sessionTitle(s), from: Date.parse(s.started_at), to: Date.parse(s.ended_at) }))

  const cursorPoint = data.positionAt[cursor] ?? null
  const formatTick = tickFormat(from, to)
  const at = data.x[cursor]
  const dim: [number, number][] = [
    [from, start],
    [end, to],
  ]

  return (
    <>
      <PageHeader title={sessionTitle(session)} scope="vehicle" parent={parent}>
        <Button
          variant="outline"
          size="icon-sm"
          aria-label="Previous session"
          disabled={!previous}
          onClick={() => previous && goTo(previous)}
        >
          <ChevronLeft />
        </Button>
        <Button
          variant="outline"
          size="icon-sm"
          aria-label="Next session"
          disabled={!next}
          onClick={() => next && goTo(next)}
        >
          <ChevronRight />
        </Button>
        {manage &&
          (removed ? (
            <Button variant="outline" size="sm" disabled={reset.isPending} onClick={() => reset.mutate(session.id)}>
              Restore
            </Button>
          ) : (
            <>
              <Button variant="outline" size="sm" onClick={() => setEditing(true)}>
                <Pencil />
                Edit
              </Button>
              <Button variant="outline" size="sm" onClick={() => setSplitting(true)}>
                <Scissors />
                Split
              </Button>
              <Button variant="outline" size="sm" onClick={() => setMerging(true)}>
                <Combine />
                Merge
              </Button>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant="outline" size="icon-sm" aria-label="More actions">
                    <Ellipsis />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="w-48">
                  {session.origin === 'inferred' && session.edited_at && (
                    <DropdownMenuItem onSelect={() => reset.mutate(session.id)}>Undo edits</DropdownMenuItem>
                  )}
                  <DropdownMenuItem variant="destructive" onSelect={() => setDismissing(true)}>
                    Remove
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </>
          ))}
      </PageHeader>

      <div className="space-y-4 p-4 md:p-6">
        <StatGrid className="grid-cols-2 md:grid-cols-3 xl:grid-cols-6">
          <Stat label="Started" value={clockFormat.format(new Date(start))} hint={dayFormat.format(new Date(start))} />
          <Stat label="Ended" value={clockFormat.format(new Date(end))} hint={dayFormat.format(new Date(end))} />
          <Stat label="Duration" value={formatDuration(sessionSeconds(session))} />
          <Stat
            label="Distance"
            value={session.distance_m === null ? '—' : units.distance(session.distance_m).value.toFixed(2)}
            unit={units.distance(0).unit}
          />
          <Stat
            label="Top speed"
            value={session.max_speed === null ? '—' : units.speed(session.max_speed).value.toFixed(0)}
            unit={speedUnit}
          />
          <Stat
            label="Origin"
            value={
              removed ? 'Removed' : session.origin === 'manual' ? 'Added' : session.edited_at ? 'Edited' : 'Detected'
            }
            hint={session.locked && !removed ? 'Detection won’t move it' : undefined}
          />
        </StatGrid>

        <div className="grid gap-4 xl:grid-cols-12">
          <Panel
            title="Route"
            meta={
              data.points.length > 0 ? (
                <SpeedLegend max={units.speed(data.maxSpeed).value} unit={speedUnit} />
              ) : undefined
            }
            className={footage.length > 0 ? 'xl:col-span-7' : 'xl:col-span-9'}
            bodyClassName="p-0"
          >
            <div className="h-[460px] overflow-hidden rounded-b-xl">
              {series.isPending ? (
                <Empty>Loading route…</Empty>
              ) : data.points.length === 0 ? (
                <Empty>
                  No location data around this session.{' '}
                  <Link
                    to="/$org/vehicles/$vehicle"
                    params={{ org: org.slug, vehicle: vehicle.slug }}
                    className="text-hud hover:underline"
                  >
                    Choose location signals
                  </Link>
                </Empty>
              ) : (
                <RouteMap points={data.points} cursor={cursorPoint} maxSpeed={data.maxSpeed} onCursor={setCursor} />
              )}
            </div>
          </Panel>

          <div className={cn('space-y-4', footage.length > 0 ? 'xl:col-span-5' : 'xl:col-span-3')}>
            {footage.length > 0 && <SessionVideo orgId={org.id} videos={footage} at={at} onTime={seekTo} />}
            <Panel title="At cursor" channel={clockFormat.format(new Date(at))}>
              <dl className="divide-y text-sm">
                <Readout label="Speed" value={fixed(units.speed(data.speed[cursor]).value, 0)} unit={speedUnit} />
                <Readout
                  label="Altitude"
                  value={fixed(units.altitude(data.altitude[cursor]).value, 0)}
                  unit={altitudeUnit}
                />
                <Readout label="Heading" value={fixed(data.heading[cursor], 0)} unit="°" />
                <Readout
                  label="Position"
                  value={
                    Number.isFinite(data.latitude[cursor]) && Number.isFinite(data.longitude[cursor])
                      ? `${data.latitude[cursor].toFixed(5)}, ${data.longitude[cursor].toFixed(5)}`
                      : '—'
                  }
                />
                <Readout label="In session" value={at < start ? 'Before it' : at > end ? 'After it' : 'Yes'} />
              </dl>
            </Panel>
          </div>
        </div>

        <Panel title="Timeline" meta={sessionTimes(session)}>
          <Timeline
            x={data.x}
            present={data.present}
            session={[start, end]}
            others={others}
            video={footage.map(videoSpan)}
            cursor={cursor}
            onCursor={setCursor}
          />
        </Panel>

        <div className="grid gap-4 xl:grid-cols-2">
          <Panel title="Speed" channel={universal.speed}>
            <LineChart
              x={data.x}
              series={[
                {
                  key: 'speed',
                  label: 'Speed',
                  color: 'var(--series-1)',
                  values: data.speed.map((v) => units.speed(v).value),
                },
              ]}
              domain={[0, niceMax(units.speed(data.maxSpeed).value)]}
              unit={speedUnit}
              height={200}
              formatX={formatTick}
              ticks={timeTicks}
              dim={dim}
              hover={cursor}
              onHover={(i) => i !== null && setCursor(i)}
            />
          </Panel>
          <Panel title="Altitude" channel={universal.altitude}>
            <LineChart
              x={data.x}
              series={[
                {
                  key: 'altitude',
                  label: 'Altitude',
                  color: 'var(--series-2)',
                  values: data.altitude.map((v) => units.altitude(v).value),
                },
              ]}
              domain={[
                Math.floor(units.altitude(data.altitudeDomain[0]).value),
                Math.ceil(units.altitude(data.altitudeDomain[1]).value),
              ]}
              unit={altitudeUnit}
              height={200}
              formatX={formatTick}
              ticks={timeTicks}
              dim={dim}
              hover={cursor}
              onHover={(i) => i !== null && setCursor(i)}
            />
          </Panel>
        </div>
      </div>

      <SessionDialog scope={scope} session={session} open={editing} onOpenChange={setEditing} />
      <SplitDialog
        scope={scope}
        session={splitting ? session : null}
        at={at > start && at < end ? new Date(at).toISOString() : undefined}
        onOpenChange={(open) => !open && setSplitting(false)}
      />
      <MergeDialog
        scope={scope}
        session={merging ? session : null}
        candidates={[previous, next].filter((s): s is VehicleSession => s !== null)}
        onOpenChange={(open) => !open && setMerging(false)}
        onMerged={(merged) => merged.id !== session.id && goTo(merged)}
      />
      <ConfirmDialog
        open={dismissing}
        onOpenChange={setDismissing}
        title={`Remove ${sessionTitle(session)}?`}
        description={
          session.origin === 'manual'
            ? 'It is deleted. The data it covered is kept.'
            : 'Detection won’t find it again. The data it covered is kept, and you can restore it from removed sessions.'
        }
        action="Remove"
        onConfirm={async () => {
          await dismiss.mutateAsync(session.id)
          void navigate({ to: '/$org/$vehicle/sessions', params: { org: org.slug, vehicle: vehicle.slug } })
        }}
      />
    </>
  )
}

function grid(
  result: SeriesResult | undefined,
  from: number,
  to: number,
  bucketMs: number,
  start: number,
  end: number,
) {
  const n = Math.max(2, Math.round((to - from) / bucketMs) + 1)
  const x = Array.from({ length: n }, (_, i) => from + i * bucketMs)
  const column = (name: string) => {
    const values = new Array<number>(n).fill(Number.NaN)
    for (const [t, v] of result?.series.find((s) => s.name === name)?.points ?? []) {
      const i = Math.round((t - from) / bucketMs)
      if (i >= 0 && i < n) values[i] = v
    }
    return values
  }
  const latitude = column(universal.latitude)
  const longitude = column(universal.longitude)
  const speed = column(universal.speed)
  const altitude = column(universal.altitude)
  const heading = column(universal.heading)

  const points: RoutePoint[] = []
  const positionAt: (RoutePoint | undefined)[] = new Array(n)
  let current: RoutePoint | undefined
  let maxSpeed = 0
  for (let i = 0; i < n; i++) {
    if (Number.isFinite(latitude[i]) && Number.isFinite(longitude[i])) {
      current = {
        i,
        lat: latitude[i],
        lng: longitude[i],
        speed: Number.isFinite(speed[i]) ? speed[i] : 0,
        inSession: x[i] >= start && x[i] <= end,
      }
      points.push(current)
    }
    positionAt[i] = current
    if (x[i] >= start && x[i] <= end && Number.isFinite(speed[i])) maxSpeed = Math.max(maxSpeed, speed[i])
  }
  for (let i = 0; i < n && !positionAt[i]; i++) positionAt[i] = points[0]

  const present = x.map((_, i) => [latitude, longitude, speed, altitude, heading].some((c) => Number.isFinite(c[i])))
  const altitudes = altitude.filter(Number.isFinite)
  const low = altitudes.length ? Math.min(...altitudes) : 0
  const high = altitudes.length ? Math.max(...altitudes) : 100
  const margin = Math.max(5, (high - low) * 0.1)
  const altitudeDomain: [number, number] = [Math.floor(low - margin), Math.ceil(high + margin)]

  return { x, latitude, longitude, speed, altitude, heading, present, points, positionAt, maxSpeed, altitudeDomain }
}

function niceMax(v: number) {
  if (v <= 0) return 10
  const magnitude = 10 ** Math.floor(Math.log10(v))
  return Math.ceil(v / magnitude) * magnitude
}

function fixed(v: number, digits: number) {
  return Number.isFinite(v) ? v.toFixed(digits) : '—'
}

function Readout({ label, value, unit }: { label: string; value: string; unit?: string }) {
  return (
    <div className="flex items-baseline justify-between gap-3 py-2 first:pt-0 last:pb-0">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="font-mono tabular-nums">
        {value}
        {unit && value !== '—' && <span className="ml-1 text-[10px] text-muted-foreground">{unit}</span>}
      </dd>
    </div>
  )
}

function SpeedLegend({ max, unit }: { max: number; unit: string }) {
  return (
    <div className="flex items-center gap-2 font-mono text-[11px] text-muted-foreground">
      <span className="flex items-center gap-1.5 font-sans text-xs">
        <span className="size-2.5 rounded-full border-2 border-foreground bg-foreground" />
        Start
      </span>
      <span className="mr-2 flex items-center gap-1.5 font-sans text-xs">
        <span className="size-2.5 rounded-full border-2 border-foreground bg-panel" />
        End
      </span>
      <span>0</span>
      <span
        className="h-1.5 w-24 rounded-full"
        style={{
          background:
            'linear-gradient(to right, var(--seq-1), var(--seq-2), var(--seq-3), var(--seq-4), var(--seq-5), var(--seq-6), var(--seq-7))',
        }}
      />
      <span>
        {max.toFixed(0)} {unit}
      </span>
    </div>
  )
}

function Empty({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex h-full items-center justify-center p-6 text-center text-sm text-muted-foreground">
      <p>{children}</p>
    </div>
  )
}
