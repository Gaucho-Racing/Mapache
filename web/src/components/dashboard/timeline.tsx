import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { ChevronDown, Pause, Play } from 'lucide-react'
import { useEffect, useMemo, useState, type PointerEvent as ReactPointerEvent } from 'react'
import { linear, tickFormat, timeTicks, useWidth } from '@/components/charts/scale'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { cursorTime, followWindow, useCursorState, type CursorStore } from '@/hooks/use-cursor'
import { request } from '@/lib/api'
import { formatCompact } from '@/lib/format'
import { vehicleQueryPath, type SQLResult } from '@/lib/query'
import { durationToken, encode, resolve, zoneOf, type Timeframe } from '@/lib/timeframe'
import { cn } from '@/lib/utils'

const buckets = [
  100, 250, 500, 1_000, 2_000, 5_000, 10_000, 15_000, 30_000, 60_000, 120_000, 300_000, 600_000, 900_000, 1_800_000,
  3_600_000, 7_200_000, 10_800_000, 21_600_000, 43_200_000, 86_400_000,
]
const speeds = [1, 2, 5, 10, 30, 60]
const follows: { ms: number | null; label: string }[] = [
  { ms: null, label: 'Whole range' },
  { ms: 30_000, label: '30 seconds' },
  { ms: 60_000, label: '1 minute' },
  { ms: 120_000, label: '2 minutes' },
  { ms: 300_000, label: '5 minutes' },
  { ms: 600_000, label: '10 minutes' },
]
const BARS = 34
const AXIS = 14

type Counts = { from: number; to: number; bucket: number; x: number[]; n: number[]; total: number }

const bucketFor = (span: number) => buckets.find((b) => b >= span / 160) ?? buckets[buckets.length - 1]

function useCounts(orgId: string, vehicleId: string, tf: Timeframe) {
  return useQuery({
    queryKey: ['query', orgId, vehicleId, 'timeline', encode(tf)] as const,
    queryFn: async (): Promise<Counts> => {
      const { from, to } = resolve(tf)
      const bucket = bucketFor(to - from)
      const result = await request<SQLResult>('POST', `${vehicleQueryPath(orgId, vehicleId)}/sql`, {
        sql: `SELECT toStartOfInterval(ts, INTERVAL ${bucket} MILLISECOND) AS t, count() AS n FROM readings GROUP BY t ORDER BY t`,
        from: new Date(from).toISOString(),
        to: new Date(to).toISOString(),
      })
      const byTime = new Map(result.rows.map((r) => [Number(r[0]), Number(r[1])]))
      const x: number[] = []
      const n: number[] = []
      let total = 0
      for (let t = Math.floor(from / bucket) * bucket; t < to; t += bucket) {
        const count = byTime.get(t) ?? 0
        x.push(t)
        n.push(count)
        total += count
      }
      return { from, to, bucket, x, n, total }
    },
    refetchInterval: tf.kind === 'relative' && tf.live ? 10_000 : false,
    placeholderData: keepPreviousData,
    retry: false,
  })
}

export function Timeline({
  orgId,
  vehicleId,
  tf,
  tz,
  onFreeze,
}: {
  orgId: string
  vehicleId: string
  tf: Timeframe
  tz: string
  onFreeze: (tf: Timeframe) => void
}) {
  const counts = useCounts(orgId, vehicleId, tf)
  const [state, store] = useCursorState()
  const data = counts.data
  const time = cursorTime(state)
  const from = data?.from
  const to = data?.to

  useEffect(() => {
    if (!store || !state.playing || from === undefined || to === undefined) return
    let last = performance.now()
    let frame = 0
    const tick = (now: number) => {
      const s = store.get()
      const next = (s.playhead ?? from) + (now - last) * s.speed
      last = now
      if (next >= to) {
        store.set({ playhead: to, playing: false })
        return
      }
      store.set({ playhead: next })
      frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(frame)
  }, [store, state.playing, from, to])

  function toggle() {
    if (!store || !data) return
    if (state.playing) {
      store.set({ playing: false })
      return
    }
    if (tf.kind === 'relative') onFreeze({ kind: 'absolute', from: data.from, to: data.to })
    const start = state.playhead === null || state.playhead >= data.to ? data.from : state.playhead
    store.set({ playhead: start, playing: true, hover: null })
  }

  const clock = useMemo(
    () =>
      new Intl.DateTimeFormat(undefined, {
        timeZone: zoneOf(tz),
        hour: 'numeric',
        minute: '2-digit',
        second: '2-digit',
      }),
    [tz],
  )

  return (
    <div className="sticky top-14 z-10 flex items-center gap-3 border-b bg-background/80 px-4 py-2 backdrop-blur md:px-6">
      <Button
        variant="outline"
        size="icon"
        className="size-8 shrink-0"
        aria-label={state.playing ? 'Pause replay' : 'Replay'}
        disabled={!data || !store}
        onClick={toggle}
      >
        {state.playing ? <Pause /> : <Play />}
      </Button>
      <DropdownMenu>
        <DropdownMenuTrigger className="flex h-8 shrink-0 items-center gap-1 rounded-md px-2 font-mono text-xs tabular-nums outline-none hover:bg-muted focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=open]:bg-muted">
          {state.speed}×
          <ChevronDown className="size-3.5 text-muted-foreground" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-36">
          {speeds.map((s) => (
            <DropdownMenuItem
              key={s}
              onSelect={() => store?.set({ speed: s })}
              className={cn('font-mono tabular-nums', s === state.speed && 'bg-muted font-medium')}
            >
              {s}× speed
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      <DropdownMenu>
        <DropdownMenuTrigger
          title="Charts follow a window around the playhead while replaying"
          className="flex h-8 shrink-0 items-center gap-1 rounded-md px-2 text-xs outline-none hover:bg-muted focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=open]:bg-muted"
        >
          <span className="text-muted-foreground">Follow</span>
          <span className="font-mono tabular-nums">{state.follow === null ? 'all' : durationToken(state.follow)}</span>
          <ChevronDown className="size-3.5 text-muted-foreground" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-40">
          {follows.map((f) => (
            <DropdownMenuItem
              key={f.label}
              onSelect={() => store?.set({ follow: f.ms })}
              className={cn(f.ms === state.follow && 'bg-muted font-medium')}
            >
              {f.label}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      <span className="w-28 shrink-0 font-mono text-xs text-muted-foreground tabular-nums">
        {time !== null ? clock.format(time) : data ? `${formatCompact(data.total)} signals` : ''}
      </span>
      <div className="min-w-0 flex-1">
        {data && store ? (
          <Bars
            data={data}
            store={store}
            time={time}
            playhead={state.playhead}
            playing={state.playing}
            window={followWindow(state)}
            tz={tz}
          />
        ) : (
          <div style={{ height: BARS + AXIS }} />
        )}
      </div>
    </div>
  )
}

function Bars({
  data,
  store,
  time,
  playhead,
  playing,
  window,
  tz,
}: {
  data: Counts
  store: CursorStore
  time: number | null
  playhead: number | null
  playing: boolean
  window: [number, number] | null
  tz: string
}) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [inside, setInside] = useState(false)
  const sx = linear([data.from, data.to], [0, width])
  const max = Math.max(1, ...data.n)
  const sy = linear([0, max], [BARS, 2])
  const step = sx(data.from + data.bucket) - sx(data.from)
  const gap = step > 6 ? 2 : step > 3 ? 1 : 0
  const format = tickFormat(data.from, data.to, zoneOf(tz))
  const ticks = timeTicks(data.from, data.to, Math.max(2, Math.floor(width / 120))).filter(
    (t) => t >= data.from && t <= data.to,
  )
  const hoverIndex = time === null ? -1 : Math.floor((time - data.x[0]) / data.bucket)

  const timeAt = (e: ReactPointerEvent<SVGRectElement>) => {
    const box = e.currentTarget.getBoundingClientRect()
    const ratio = Math.min(1, Math.max(0, (e.clientX - box.left) / box.width))
    return data.from + ratio * (data.to - data.from)
  }

  return (
    <div ref={ref} className="relative" style={{ height: BARS + AXIS }}>
      {width > 0 && (
        <svg width={width} height={BARS + AXIS} className="overflow-visible" role="img" aria-label="Signals over time">
          {data.x.map((t, i) =>
            data.n[i] > 0 ? (
              <rect
                key={t}
                x={sx(t) + gap / 2}
                y={sy(data.n[i])}
                width={Math.max(1, step - gap)}
                height={BARS - sy(data.n[i])}
                rx={Math.min(2, Math.max(0, (step - gap) / 2))}
                className={cn('fill-series-1', playhead !== null && t > playhead && 'opacity-35')}
              />
            ) : null,
          )}
          {window && (
            <rect
              x={Math.max(0, sx(window[0]))}
              y={0}
              width={Math.max(0, Math.min(width, sx(window[1])) - Math.max(0, sx(window[0])))}
              height={BARS}
              rx={3}
              className="fill-hud/15 stroke-hud/50"
            />
          )}
          <line x1={0} x2={width} y1={BARS} y2={BARS} className="stroke-chart-axis" />
          {ticks.map((t) => (
            <text
              key={t}
              x={sx(t)}
              y={BARS + AXIS - 2}
              textAnchor="middle"
              className="fill-subtle-foreground font-mono text-[10px] tabular-nums"
            >
              {format(t)}
            </text>
          ))}
          {playhead !== null && (
            <path
              d={`M${sx(playhead) - 4},0 L${sx(playhead) + 4},0 L${sx(playhead)},5 Z`}
              className="fill-hud"
              aria-hidden
            />
          )}
          {time !== null && time >= data.from && time <= data.to && (
            <line x1={sx(time)} x2={sx(time)} y1={0} y2={BARS} className="stroke-hud" strokeWidth={1} />
          )}
          <rect
            x={0}
            y={0}
            width={width}
            height={BARS + AXIS}
            fill="transparent"
            className="cursor-pointer touch-none"
            onPointerEnter={() => setInside(true)}
            onPointerMove={(e) => {
              const t = timeAt(e)
              if (e.buttons === 1) store.set({ playhead: t, hover: null })
              else store.set({ hover: t })
            }}
            onPointerDown={(e) => {
              e.currentTarget.setPointerCapture(e.pointerId)
              store.set({ playhead: timeAt(e), hover: null })
            }}
            onPointerLeave={() => {
              setInside(false)
              store.set({ hover: null })
            }}
          />
        </svg>
      )}
      {inside && !playing && time !== null && hoverIndex >= 0 && hoverIndex < data.n.length && (
        <div
          className="pointer-events-none absolute top-full z-20 mt-1 rounded-md border bg-popover px-2 py-1 text-xs text-popover-foreground shadow-md"
          style={sx(time) > width / 2 ? { right: width - sx(time) } : { left: sx(time) }}
        >
          <span className="font-mono font-semibold tabular-nums">{data.n[hoverIndex].toLocaleString()}</span>
          <span className="text-muted-foreground"> signals</span>
        </div>
      )}
    </div>
  )
}
