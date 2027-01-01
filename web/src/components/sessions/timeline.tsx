import { Pause, Play } from 'lucide-react'
import { FilterMenu } from '@/components/app/filter-menu'
import { SessionTrack, type TrackSession, type TrackTrace } from '@/components/sessions/session-track'
import { Button } from '@/components/ui/button'
import { formatDuration } from '@/lib/format'
import { playbackRates, usePlayback, type Playback, type PlaybackRate } from '@/lib/playback'

type TimelineProps = {
  window: [number, number]
  session: [number, number]
  sessions: TrackSession[]
  data: [number, number][]
  trace?: TrackTrace
  video: [number, number][]
  playback: Playback
  edits?: Pick<Parameters<typeof SessionTrack>[0], 'onRetime' | 'onSplit' | 'onMerge'>
}

const rateOptions = playbackRates.map((r) => ({ value: String(r), label: `${r}×` }))

const clockFormat = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit', second: '2-digit' })

function signedDuration(ms: number) {
  const seconds = ms / 1000
  if (Math.abs(seconds) < 0.5) return 'at start'
  return seconds < 0 ? `${formatDuration(-seconds)} before start` : `+${formatDuration(seconds)}`
}

export function Timeline({ window, session, sessions, data, trace, video, playback, edits }: TimelineProps) {
  const time = usePlayback(playback, (p) => p.time)
  const playing = usePlayback(playback, (p) => p.playing)
  const rate = usePlayback(playback, (p) => p.rate)
  const second = Math.floor(time / 1000) * 1000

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
          {trace && (
            <span className="flex items-center gap-1.5">
              <span className="h-2.5 w-4 rounded-sm bg-foreground/10" />
              Speed
            </span>
          )}
          {video.length > 0 && (
            <span className="flex items-center gap-1.5">
              <span className="h-1.5 w-4 rounded-full bg-foreground/60" />
              Video
            </span>
          )}
        </div>
      </div>

      <div
        role="slider"
        tabIndex={0}
        aria-label="Timeline"
        aria-valuemin={window[0]}
        aria-valuemax={window[1]}
        aria-valuenow={time}
        aria-valuetext={clockFormat.format(new Date(second))}
        onKeyDown={onKeyDown}
        className="rounded-md outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
      >
        <SessionTrack
          window={window}
          sessions={sessions}
          data={data}
          trace={trace}
          video={video}
          cursor={time}
          editable={edits !== undefined}
          onSeek={(ms) => playback.seek(ms)}
          {...edits}
        />
      </div>
      {edits && (
        <p className="text-xs text-muted-foreground">
          Drag an edge to retime, press S to split at the pointer, or use the button between two sessions to merge them.
        </p>
      )}
    </div>
  )
}
