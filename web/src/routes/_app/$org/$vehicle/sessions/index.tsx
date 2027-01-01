import { useInfiniteQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { Ellipsis, Plus, Radar, SlidersHorizontal } from 'lucide-react'
import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { FilterMenu, SearchInput } from '@/components/app/filters'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { Heatmap } from '@/components/charts/heatmap'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { MergeDialog, SessionDialog, SplitDialog } from '@/components/sessions/session-dialogs'
import { SettingsDialog } from '@/components/sessions/settings-dialog'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Segmented } from '@/components/ui/segmented'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useAccess, useOrg } from '@/hooks/use-org'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { formatAgo, formatDuration } from '@/lib/format'
import {
  sessionSeconds,
  sessionsQuery,
  sessionTimes,
  sessionTitle,
  useDismissSession,
  useResetSession,
  type VehicleSession,
} from '@/lib/sessions'
import { useUnits } from '@/lib/units'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/_app/$org/$vehicle/sessions/')({
  component: Sessions,
})

type Activity = 'time' | 'distance'
const activities: { value: Activity; label: string }[] = [
  { value: 'time', label: 'Drive time' },
  { value: 'distance', label: 'Distance' },
]

const origins = ['Detected', 'Edited', 'Added'] as const
type Origin = (typeof origins)[number]

function originOf(s: VehicleSession): Origin {
  if (s.origin === 'manual') return 'Added'
  return s.edited_at ? 'Edited' : 'Detected'
}

const views = ['Current', 'Removed'] as const
type View = (typeof views)[number]

const weeks = 26
const weekdays = ['Mon', '', 'Wed', '', 'Fri', '', 'Sun']
const dayMs = 86_400_000

function Sessions() {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const access = useAccess(org.id)
  const manage = access.can('sessions.manage') && vehicle.archived_at === null
  const scope = { orgId: org.id, vehicleId: vehicle.id }
  const units = useUnits()

  const [view, setView] = useState<View>('Current')
  const removed = view === 'Removed'
  const list = useInfiniteQuery(sessionsQuery(org.id, vehicle.id, removed))
  const sessions = useMemo(() => list.data?.pages.flat() ?? [], [list.data])

  const [query, setQuery] = useState('')
  const [origin, setOrigin] = useState<Origin | null>(null)
  const [adding, setAdding] = useState(false)
  const [settings, setSettings] = useState(false)
  const [editing, setEditing] = useState<VehicleSession | null>(null)
  const [splitting, setSplitting] = useState<VehicleSession | null>(null)
  const [merging, setMerging] = useState<VehicleSession | null>(null)
  const [dismissing, setDismissing] = useState<VehicleSession | null>(null)
  const dismiss = useDismissSession(org.id, vehicle.id)
  const reset = useResetSession(org.id, vehicle.id)

  const [monday] = useState(() => startOfWeek(new Date()))
  const since = monday.getTime() - (weeks - 1) * 7 * dayMs
  const oldest = sessions.at(-1)
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = list
  useEffect(() => {
    if (!removed && hasNextPage && !isFetchingNextPage && oldest && Date.parse(oldest.started_at) > since) {
      void fetchNextPage()
    }
  }, [removed, hasNextPage, isFetchingNextPage, fetchNextPage, oldest, since])

  const filtered = sessions.filter(
    (s) => (!origin || originOf(s) === origin) && sessionTitle(s).toLowerCase().includes(query.toLowerCase()),
  )
  const totals = useMemo(() => summarize(sessions), [sessions])
  const [activity, setActivity] = useState<Activity>('time')
  const minutes = useMemo(() => perDay(sessions, monday, (s) => sessionSeconds(s) / 60), [sessions, monday])
  const meters = useMemo(() => perDay(sessions, monday, (s) => s.distance_m ?? 0), [sessions, monday])
  const distances = meters.map((m) => units.distance(m).value)
  const distanceMax = niceCeil(Math.max(...distances))

  const neighbors = (s: VehicleSession) => {
    const i = sessions.findIndex((x) => x.id === s.id)
    return [sessions[i + 1], sessions[i - 1]].filter((x): x is VehicleSession => x !== undefined)
  }

  return (
    <>
      <PageHeader title="Sessions" scope="vehicle">
        {manage && (
          <>
            <Button variant="outline" size="sm" onClick={() => setSettings(true)}>
              <SlidersHorizontal />
              Detection
            </Button>
            <Button variant="outline" size="sm" onClick={() => setAdding(true)}>
              <Plus />
              Add session
            </Button>
          </>
        )}
      </PageHeader>

      <div className="space-y-4 p-4 md:p-6">
        <div className="grid gap-4 xl:grid-cols-12">
          <Panel
            title="Totals"
            meta={list.hasNextPage ? `latest ${sessions.length}` : undefined}
            className="xl:col-span-4"
          >
            <StatGrid className="grid-cols-2">
              <Stat label="Sessions" value={list.data ? String(totals.count) : '—'} size="lg" />
              <Stat label="Drive time" value={list.data ? formatDuration(totals.seconds) : '—'} size="lg" />
              <Stat
                label="Distance"
                value={list.data ? units.distance(totals.meters).value.toFixed(1) : '—'}
                unit={units.distance(0).unit}
                size="lg"
              />
              <Stat
                label="Top speed"
                value={totals.topSpeed === null ? '—' : units.speed(totals.topSpeed).value.toFixed(0)}
                unit={units.speed(0).unit}
                size="lg"
              />
            </StatGrid>
          </Panel>

          <Panel
            title="Activity"
            channel="Per day"
            meta={`Last ${weeks} weeks`}
            actions={
              <Segmented
                label="Activity"
                value={activity}
                options={activities}
                onChange={setActivity}
                className="h-7 [&>button]:px-2 [&>button]:text-xs"
              />
            }
            className="xl:col-span-8"
          >
            {activity === 'time' ? (
              <Heatmap
                key="time"
                values={minutes}
                rows={7}
                columns={weeks}
                domain={[0, 120]}
                emptyAtMin
                cellClassName="h-[22px]"
                rowLabelClassName="leading-[22px]"
                rowLabel={(row) => weekdays[row]}
                cellLabel={(row, column) => dayLabel(monday, row, column)}
                format={(v) => formatDuration(v * 60)}
              />
            ) : (
              <Heatmap
                key="distance"
                values={distances}
                rows={7}
                columns={weeks}
                domain={[0, distanceMax]}
                emptyAtMin
                cellClassName="h-[22px]"
                rowLabelClassName="leading-[22px]"
                rowLabel={(row) => weekdays[row]}
                cellLabel={(row, column) => dayLabel(monday, row, column)}
                format={(v) => `${v.toFixed(v < 10 ? 1 : 0)} ${units.distance(0).unit}`}
              />
            )}
          </Panel>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <SearchInput
            placeholder="Search sessions"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="w-full sm:w-64"
          />
          <FilterMenu label="Origin" value={origin} options={origins} onChange={setOrigin} />
          <FilterMenu label="Show" value={view} options={views} onChange={(v) => setView(v ?? 'Current')} />
        </div>

        <FormError error={list.error ?? dismiss.error ?? reset.error} />

        <Panel
          title={removed ? 'Removed sessions' : 'All sessions'}
          meta={list.data && `${filtered.length} of ${sessions.length}${list.hasNextPage ? '+' : ''}`}
          bodyClassName="px-0 pb-0"
        >
          {list.data && sessions.length === 0 ? (
            <div className="flex flex-col items-center gap-2 border-t px-4 py-10 text-center">
              <Radar className="size-5 text-muted-foreground" />
              <div className="text-sm font-medium">{removed ? 'Nothing removed' : 'No sessions yet'}</div>
              {!removed && (
                <p className="max-w-sm text-xs text-muted-foreground">
                  Sessions appear here on their own once this car uploads data, split by gaps, parking, and its GPS.
                </p>
              )}
            </div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Session</TableHead>
                  <TableHead className="text-right">Duration</TableHead>
                  <TableHead className="text-right">Distance</TableHead>
                  <TableHead className="text-right">Top speed</TableHead>
                  <TableHead>Origin</TableHead>
                  <TableHead>When</TableHead>
                  {manage && <TableHead className="w-10" />}
                </TableRow>
              </TableHeader>
              <TableBody>
                {filtered.map((s) => (
                  <TableRow key={s.id} className="relative">
                    <TableCell>
                      <Link
                        to="/$org/$vehicle/sessions/$session"
                        params={{ org: org.slug, vehicle: vehicle.slug, session: s.id }}
                        className="font-medium outline-none after:absolute after:inset-0 focus-visible:underline"
                      >
                        {sessionTitle(s)}
                      </Link>
                      <div className="font-mono text-xs text-muted-foreground">{sessionTimes(s)}</div>
                    </TableCell>
                    <Num>{formatDuration(sessionSeconds(s))}</Num>
                    <Num>
                      {s.distance_m === null ? '—' : units.distance(s.distance_m).value.toFixed(2)}{' '}
                      <Unit>{units.distance(0).unit}</Unit>
                    </Num>
                    <Num>
                      {s.max_speed === null ? '—' : units.speed(s.max_speed).value.toFixed(0)}{' '}
                      <Unit>{units.speed(0).unit}</Unit>
                    </Num>
                    <TableCell>
                      <Badge variant="outline">{originOf(s)}</Badge>
                    </TableCell>
                    <TableCell className="text-muted-foreground">{formatAgo(s.started_at)}</TableCell>
                    {manage && (
                      <TableCell className="relative z-10">
                        <DropdownMenu>
                          <DropdownMenuTrigger asChild>
                            <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${sessionTitle(s)}`}>
                              <Ellipsis />
                            </Button>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="end" className="w-48">
                            {removed ? (
                              <DropdownMenuItem onSelect={() => reset.mutate(s.id)}>Restore</DropdownMenuItem>
                            ) : (
                              <>
                                <DropdownMenuItem onSelect={() => setEditing(s)}>Edit</DropdownMenuItem>
                                <DropdownMenuItem onSelect={() => setSplitting(s)}>Split</DropdownMenuItem>
                                <DropdownMenuItem onSelect={() => setMerging(s)}>Merge</DropdownMenuItem>
                                {s.origin === 'inferred' && s.edited_at && (
                                  <DropdownMenuItem onSelect={() => reset.mutate(s.id)}>Undo edits</DropdownMenuItem>
                                )}
                                <DropdownMenuSeparator />
                                <DropdownMenuItem variant="destructive" onSelect={() => setDismissing(s)}>
                                  Remove
                                </DropdownMenuItem>
                              </>
                            )}
                          </DropdownMenuContent>
                        </DropdownMenu>
                      </TableCell>
                    )}
                  </TableRow>
                ))}
                {list.data && sessions.length > 0 && filtered.length === 0 && (
                  <TableRow>
                    <TableCell colSpan={7} className="py-10 text-center text-muted-foreground">
                      No sessions match these filters.
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          )}
          {list.hasNextPage && (
            <div className="flex justify-center border-t p-3">
              <Button
                variant="ghost"
                size="sm"
                disabled={list.isFetchingNextPage}
                onClick={() => void list.fetchNextPage()}
              >
                Load more
              </Button>
            </div>
          )}
        </Panel>
      </div>

      <SessionDialog scope={scope} open={adding} onOpenChange={setAdding} />
      <SessionDialog
        scope={scope}
        session={editing ?? undefined}
        open={editing !== null}
        onOpenChange={(open) => !open && setEditing(null)}
      />
      <SplitDialog scope={scope} session={splitting} onOpenChange={(open) => !open && setSplitting(null)} />
      <MergeDialog
        scope={scope}
        session={merging}
        candidates={merging ? neighbors(merging) : []}
        onOpenChange={(open) => !open && setMerging(null)}
      />
      <SettingsDialog orgId={org.id} vehicleId={vehicle.id} open={settings} onOpenChange={setSettings} />
      <ConfirmDialog
        open={dismissing !== null}
        onOpenChange={(open) => !open && setDismissing(null)}
        title={dismissing ? `Remove ${sessionTitle(dismissing)}?` : ''}
        description={
          dismissing?.origin === 'manual'
            ? 'It is deleted. The data it covered is kept.'
            : 'Detection won’t find it again. The data it covered is kept, and you can restore it from removed sessions.'
        }
        action="Remove"
        onConfirm={async () => {
          if (dismissing) await dismiss.mutateAsync(dismissing.id)
        }}
      />
    </>
  )
}

function summarize(sessions: VehicleSession[]) {
  let seconds = 0
  let meters = 0
  let topSpeed: number | null = null
  for (const s of sessions) {
    seconds += sessionSeconds(s)
    meters += s.distance_m ?? 0
    if (s.max_speed !== null && (topSpeed === null || s.max_speed > topSpeed)) topSpeed = s.max_speed
  }
  return { count: sessions.length, seconds, meters, topSpeed }
}

function startOfWeek(now: Date) {
  const d = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  d.setDate(d.getDate() - ((d.getDay() + 6) % 7))
  return d
}

// perDay lays sessions out row-major by weekday (Monday first) over the last
// weeks ending with this one. A session crossing local midnight is split
// between days in proportion to its time on each.
function perDay(sessions: VehicleSession[], monday: Date, amount: (s: VehicleSession) => number) {
  const values = new Array<number>(7 * weeks).fill(0)
  const first = new Date(monday)
  first.setDate(first.getDate() - (weeks - 1) * 7)
  for (const s of sessions) {
    const start = Date.parse(s.started_at)
    const end = Date.parse(s.ended_at)
    const total = amount(s)
    let t = start
    while (t < end) {
      const day = new Date(t)
      const midnight = new Date(day.getFullYear(), day.getMonth(), day.getDate() + 1).getTime()
      const until = Math.min(end, midnight)
      const index = Math.floor(
        (new Date(day.getFullYear(), day.getMonth(), day.getDate()).getTime() - first.getTime()) / dayMs + 0.5,
      )
      if (index >= 0 && index < 7 * weeks) {
        const week = Math.floor(index / 7)
        const weekday = index % 7
        values[weekday * weeks + week] += (total * (until - t)) / (end - start)
      }
      t = until
    }
  }
  return values
}

function niceCeil(v: number) {
  if (!(v > 10)) return 10
  const magnitude = 10 ** Math.floor(Math.log10(v))
  const step = [1, 2, 5, 10].find((m) => m * magnitude >= v) ?? 10
  return step * magnitude
}

function dayLabel(monday: Date, row: number, column: number) {
  const date = new Date(monday)
  date.setDate(date.getDate() - (weeks - 1 - column) * 7 + row)
  return date.toLocaleDateString(undefined, { weekday: 'short', month: 'short', day: 'numeric' })
}

function Num({ children, className }: { children: ReactNode; className?: string }) {
  return <TableCell className={cn('text-right font-mono tabular-nums', className)}>{children}</TableCell>
}

function Unit({ children }: { children: ReactNode }) {
  return <span className="text-[10px] text-muted-foreground">{children}</span>
}
