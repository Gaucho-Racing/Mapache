import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { ChevronLeft, ChevronRight, Maximize2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Panel } from '@/components/hud/panel'
import { SessionTrack, type TrackSession } from '@/components/sessions/session-track'
import { Button } from '@/components/ui/button'
import { useOrg } from '@/hooks/use-org'
import { useSessionEdits } from '@/hooks/use-session-edits'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { runsOf, sessionTitle, type VehicleSession } from '@/lib/sessions'
import { seriesQuery, universal, type SeriesResult } from '@/lib/signals'

const minute = 60_000
const dayMs = 24 * 60 * minute
const targetBuckets = 1200
const bucketSteps = [1, 2, 5, 10, 15, 30, 60, 120, 300]
const names = [universal.latitude, universal.longitude, universal.speed]

const dayFormat = new Intl.DateTimeFormat(undefined, {
  weekday: 'short',
  month: 'short',
  day: 'numeric',
  year: 'numeric',
})

function addDays(day: number, n: number) {
  const d = new Date(day)
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + n).getTime()
}

function bucketFor(span: number) {
  const rough = span / 1000 / targetBuckets
  return (bucketSteps.find((s) => s >= rough) ?? bucketSteps.at(-1)!) * 1000
}

function seriesWindow(from: number, to: number) {
  const bucket = bucketFor(to - from)
  const a = Math.floor(from / bucket) * bucket
  const b = Math.ceil(to / bucket) * bucket
  return { bucket, from: a, to: b }
}

function columns(result: SeriesResult | undefined, from: number, to: number, bucket: number) {
  const n = Math.max(1, Math.round((to - from) / bucket))
  const x = Array.from({ length: n }, (_, i) => from + i * bucket)
  const present = new Array<boolean>(n).fill(false)
  const speed = new Array<number | null>(n).fill(null)
  for (const series of result?.series ?? []) {
    for (const [t, v] of series.points) {
      const i = Math.floor((t - from) / bucket)
      if (i < 0 || i >= n) continue
      present[i] = true
      if (series.name === universal.speed && Number.isFinite(v)) speed[i] = v
    }
  }
  const max = Math.max(0, ...speed.filter((v): v is number => v !== null))
  return { runs: runsOf(x, present, bucket), trace: { x: x.map((t) => t + bucket / 2), y: speed, max } }
}

// DayTimeline shows one day of a vehicle's sessions over its data, fitted to
// when the car was active, and edits them in place.
export function DayTimeline({
  sessions,
  day,
  onDayChange,
  manage,
}: {
  sessions: VehicleSession[]
  day: number
  onDayChange: (day: number) => void
  manage: boolean
}) {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const navigate = useNavigate()
  const edits = useSessionEdits(org.id, vehicle.id)
  const end = addDays(day, 1)

  const whole = seriesWindow(day, end)
  const overview = useQuery(
    seriesQuery(org.id, vehicle.id, {
      names,
      from: new Date(whole.from).toISOString(),
      to: new Date(whole.to).toISOString(),
      bucket: `${whole.bucket / 1000}s`,
    }),
  )
  const overviewRuns = useMemo(
    () => columns(overview.data, whole.from, whole.to, whole.bucket).runs,
    [overview.data, whole.from, whole.to, whole.bucket],
  )

  const nearby = useMemo(
    () => sessions.filter((s) => Date.parse(s.ended_at) > day - dayMs && Date.parse(s.started_at) < end + dayMs),
    [sessions, day, end],
  )
  const today = useMemo(
    () => nearby.filter((s) => Date.parse(s.ended_at) > day && Date.parse(s.started_at) < end),
    [nearby, day, end],
  )

  const fit = useMemo((): [number, number] => {
    const spans: [number, number][] = [
      ...today.map((s): [number, number] => [Date.parse(s.started_at), Date.parse(s.ended_at)]),
      ...overviewRuns,
    ]
    if (spans.length === 0) return [day, end]
    const lo = Math.max(day, Math.min(...spans.map((s) => s[0])))
    const hi = Math.min(end, Math.max(...spans.map((s) => s[1])))
    const pad = Math.max(5 * minute, (hi - lo) * 0.08)
    return [Math.max(day, lo - pad), Math.min(end, hi + pad)]
  }, [today, overviewRuns, day, end])

  const [zoomed, setZoomed] = useState<{ day: number; window: [number, number] } | null>(null)
  const view = zoomed?.day === day ? zoomed.window : fit

  const zoom = ([a, b]: [number, number]) => {
    const span = Math.min(end - day, Math.max(2 * minute, b - a))
    const mid = (a + b) / 2
    const from = Math.min(end - span, Math.max(day, mid - span / 2))
    setZoomed({ day, window: [from, from + span] })
  }

  const detail = seriesWindow(view[0], view[1])
  const series = useQuery({
    ...seriesQuery(org.id, vehicle.id, {
      names,
      from: new Date(detail.from).toISOString(),
      to: new Date(detail.to).toISOString(),
      bucket: `${detail.bucket / 1000}s`,
    }),
    placeholderData: keepPreviousData,
  })
  const shown = useMemo(
    () => columns(series.data, detail.from, detail.to, detail.bucket),
    [series.data, detail.from, detail.to, detail.bucket],
  )

  const byId = (id: string) => nearby.find((s) => s.id === id)!
  const track: TrackSession[] = nearby.map((s) => ({
    id: s.id,
    label: sessionTitle(s),
    from: Date.parse(s.started_at),
    to: Date.parse(s.ended_at),
  }))

  return (
    <Panel
      title="Timeline"
      channel={dayFormat.format(new Date(day))}
      meta={today.length === 0 ? 'No sessions' : `${today.length} ${today.length === 1 ? 'session' : 'sessions'}`}
      actions={
        <div className="flex items-center gap-1">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="Fit to activity"
            title="Fit to activity"
            onClick={() => setZoomed(null)}
          >
            <Maximize2 />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="Previous day"
            onClick={() => onDayChange(addDays(day, -1))}
          >
            <ChevronLeft />
          </Button>
          <Button variant="ghost" size="icon-sm" aria-label="Next day" onClick={() => onDayChange(addDays(day, 1))}>
            <ChevronRight />
          </Button>
        </div>
      }
    >
      <SessionTrack
        window={view}
        sessions={track}
        data={shown.runs}
        trace={shown.trace.max > 0 ? shown.trace : undefined}
        editable={manage}
        onZoom={zoom}
        onOpen={(id) =>
          void navigate({
            to: '/$org/$vehicle/sessions/$session',
            params: { org: org.slug, vehicle: vehicle.slug, session: id },
          })
        }
        onRetime={(id, a, b) => edits.retime(byId(id), a, b)}
        onSplit={(id, at) => edits.split(byId(id), at)}
        onMerge={(a, b) => edits.merge(byId(a), byId(b))}
        onCreate={(a, b) => edits.create(a, b)}
      />
      <p className="mt-2 text-xs text-muted-foreground">
        {manage
          ? 'Drag an edge to retime, drag across empty time to add a session, press S to split at the pointer, or use the button between two sessions to merge them. Pinch or ⌘-scroll to zoom.'
          : 'Pinch or ⌘-scroll to zoom. Select a session to open it.'}
      </p>
    </Panel>
  )
}
