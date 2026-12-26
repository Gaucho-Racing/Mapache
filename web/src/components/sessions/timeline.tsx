import { useRef } from 'react'
import { Pause, Play } from 'lucide-react'
import { linear, tickFormat, timeTicks, useWidth } from '@/components/charts/scale'
import { FilterMenu } from '@/components/app/filter-menu'
import { Button } from '@/components/ui/button'
import { formatDuration } from '@/lib/format'
import { playbackRates, usePlayback, type Playback, type PlaybackRate } from '@/lib/playback'
import { cn } from '@/lib/utils'

export type TimelineSpan = { id: string; label: string; from: number; to: number }

type TimelineProps = {
  x: number[]
  present: boolean[]
  session: [number, number]
  others: TimelineSpan[]
  video: [number, number][]
  playback: Playback
}

const rateOptions = playbackRates.map((r) => ({ value: String(r), label: `${r}×` }))

const clockFormat = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit', second: '2-digit' })

function signedDuration(ms: number) {
  const seconds = ms / 1000
  if (Math.abs(seconds) < 0.5) return 'at start'
  return seconds < 0 ? `${formatDuration(-seconds)} before start` : `+${formatDuration(seconds)}`
}

export function Timeline({ x, present, session, others, video, playback }: TimelineProps) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const time = usePlayback(playback, (p) => p.time)
  const playing = usePlayback(playback, (p) => p.playing)
  const rate = usePlayback(playback, (p) => p.rate)
  const dragging = useRef(false)
  const last = x.length - 1
  const bucketMs = x.length > 1 ? x[1] - x[0] : 1000
  const sx = linear([x[0], x[last]], [0, width])
  const second = Math.floor(time / 1000) * 1000

  const seek = (clientX: number, box: DOMRect) => {
    const ratio = Math.min(1, Math.max(0, (clientX - box.left) / box.width))
    playback.seek(x[0] + ratio * (x[last] - x[0]))
  }

  const onKeyDown = (event: React.KeyboardEvent) => {
    const step = event.shiftKey ? 10_000 : 1000
    const next =
      event.key === 'ArrowRight'
        ? time + step
        : event.key === 'ArrowLeft'
          ? time - step
          : event.key === 'Home'
            ? session[0]
            : event.key === 'End'
              ? session[1]
              : null
    if (next === null) {
      if (event.key === ' ') {
        event.preventDefault()
        playback.toggle(session[0])
      }
      return
    }
    event.preventDefault()
    playback.seek(next)
  }

  const presence: [number, number][] = []
  present.forEach((p, i) => {
    if (!p) return
    const run = presence.at(-1)
    if (run && run[1] === i - 1) run[1] = i
    else presence.push([i, i])
  })

  const ticks = timeTicks(x[0], x[last], Math.max(2, Math.floor(width / 120)))
  const formatTick = tickFormat(x[0], x[last])

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-3">
        <Button
          variant="outline"
          size="icon-sm"
          aria-label={playing ? 'Pause' : 'Play'}
          onClick={() => playback.toggle(session[0])}
        >
          {playing ? <Pause /> : <Play />}
        </Button>
        <FilterMenu
          value={String(rate)}
          options={rateOptions}
          onChange={(r) => r && playback.setRate(Number(r) as PlaybackRate)}
        />
        <div className="font-mono text-sm tabular-nums">{clockFormat.format(new Date(second))}</div>
        <div className="font-mono text-xs text-muted-foreground tabular-nums">
          {signedDuration(second - Math.floor(session[0] / 1000) * 1000)}
        </div>
        <div className="ml-auto hidden items-center gap-4 text-xs text-muted-foreground sm:flex">
          <span className="flex items-center gap-1.5">
            <span className="h-2.5 w-4 rounded-sm border border-foreground/40 bg-foreground/15" />
            This session
          </span>
          <span className="flex items-center gap-1.5">
            <span className="h-2.5 w-4 rounded-sm bg-muted-foreground/30" />
            Other sessions
          </span>
          <span className="flex items-center gap-1.5">
            <span className="h-1 w-4 rounded-full bg-muted-foreground/70" />
            Data
          </span>
          {video.length > 0 && (
            <span className="flex items-center gap-1.5">
              <span className="h-1.5 w-4 rounded-full bg-foreground/60" />
              Video
            </span>
          )}
        </div>
      </div>

      <div
        ref={ref}
        role="slider"
        tabIndex={0}
        aria-label="Timeline"
        aria-valuemin={x[0]}
        aria-valuemax={x[last]}
        aria-valuenow={time}
        aria-valuetext={clockFormat.format(new Date(second))}
        onKeyDown={onKeyDown}
        onPointerDown={(event) => {
          dragging.current = true
          event.currentTarget.setPointerCapture(event.pointerId)
          seek(event.clientX, event.currentTarget.getBoundingClientRect())
        }}
        onPointerMove={(event) => {
          if (dragging.current) seek(event.clientX, event.currentTarget.getBoundingClientRect())
        }}
        onPointerUp={() => (dragging.current = false)}
        onPointerCancel={() => (dragging.current = false)}
        className="relative h-14 cursor-pointer touch-none rounded-md bg-muted/40 outline-none select-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
      >
        {width > 0 && (
          <>
            {others.map((o) => {
              const left = sx(Math.max(o.from, x[0]))
              const span = Math.max(2, sx(Math.min(o.to, x[last])) - left)
              return (
                <div
                  key={o.id}
                  title={o.label}
                  className="absolute inset-y-2 overflow-hidden rounded-sm bg-muted-foreground/30 px-1.5 text-[10px] leading-6 text-muted-foreground"
                  style={{ left, width: span }}
                >
                  {span > 64 && <span className="truncate">{o.label}</span>}
                </div>
              )
            })}
            <div
              className="absolute inset-y-2 rounded-sm border border-foreground/40 bg-foreground/15"
              style={{ left: sx(session[0]), width: Math.max(2, sx(session[1]) - sx(session[0])) }}
            />
            {video.map(([from, to]) => (
              <div
                key={from}
                className="absolute top-0.5 flex h-1.5 items-center rounded-full bg-foreground/60"
                style={{
                  left: sx(Math.max(from, x[0])),
                  width: Math.max(2, sx(Math.min(to, x[last])) - sx(Math.max(from, x[0]))),
                }}
              />
            ))}
            {presence.map(([from, to]) => (
              <div
                key={from}
                className="absolute bottom-0.5 h-1 rounded-full bg-muted-foreground/70"
                style={{ left: sx(x[from]), width: Math.max(2, sx(x[to] + bucketMs) - sx(x[from])) }}
              />
            ))}
            <div
              className="pointer-events-none absolute inset-y-0 w-0.5 -translate-x-1/2 bg-hud"
              style={{ left: sx(time) }}
            >
              <div className="absolute -top-1 left-1/2 size-2.5 -translate-x-1/2 rounded-full border-2 border-panel bg-hud" />
            </div>
          </>
        )}
      </div>

      <div className="relative h-4">
        {width > 0 &&
          ticks.map((t) => (
            <span
              key={t}
              className={cn(
                'absolute -translate-x-1/2 font-mono text-[10px] whitespace-nowrap text-subtle-foreground tabular-nums',
              )}
              style={{ left: sx(t) }}
            >
              {formatTick(t)}
            </span>
          ))}
      </div>
    </div>
  )
}
