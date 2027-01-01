import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import Hls, { type Fragment } from 'hls.js'
import {
  CircleCheck,
  LoaderCircle,
  Maximize,
  Minimize,
  OctagonAlert,
  Pause,
  Play,
  Volume2,
  VolumeX,
} from 'lucide-react'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { FilterMenu } from '@/components/app/filter-menu'
import { PageHeader } from '@/components/app/page-header'
import { LiveDot } from '@/components/dashboard/status'
import { Panel } from '@/components/hud/panel'
import { ControlButton, QualityMenu, Scrubber, type TimeRange } from '@/components/video/player-controls'
import { Stat, StatGrid } from '@/components/hud/stat'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useOrg } from '@/hooks/use-org'
import { useMediaLoading } from '@/hooks/use-media-loading'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { errorMessage } from '@/lib/api'
import { requireFlag } from '@/lib/flags'
import { playlistUrl, videosQuery, videoToWall, wallToVideo, type Video } from '@/lib/media'
import {
  followLevelFragments,
  startingQuality,
  noQuality,
  QualityControl,
  type Picture,
  type QualityState,
} from '@/lib/quality'
import { LoadingOverlay } from '@/components/video/loading-overlay'
import { prefetchingLoader, SegmentPrefetcher, type Download, type PrefetchStatus } from '@/lib/segment-prefetch'
import { accessToken } from '@/lib/session'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/_app/$org/$vehicle/videos')({
  beforeLoad: ({ context }) => requireFlag(context, 'web.debug'),
  validateSearch: (search: Record<string, unknown>): { video?: string } =>
    typeof search.video === 'string' ? { video: search.video } : {},
  component: Videos,
})

function Videos() {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const { video: selectedId } = Route.useSearch()
  const videos = useQuery(videosQuery(org.id, vehicle.id))
  const list = videos.data ?? []
  const selected = list.find((v) => v.id === selectedId) ?? list[0]
  const recording = list.some((v) => v.recording)

  return (
    <>
      <PageHeader title="Videos" scope="vehicle" debug>
        {recording && (
          <Button asChild variant="outline" size="sm">
            <Link to="/$org/$vehicle/live" params={{ org: org.slug, vehicle: vehicle.slug }}>
              <LiveDot className="size-1.5" />
              Watch live
            </Link>
          </Button>
        )}
      </PageHeader>
      <div className="grid gap-4 p-4 md:p-6 xl:grid-cols-12">
        <div className="space-y-4 xl:col-span-8">
          {selected ? (
            <Player key={selected.id} orgId={org.id} video={selected} />
          ) : (
            <Panel title="Player">
              <p className="py-10 text-center text-sm text-muted-foreground">
                {videos.isPending ? 'Loading videos…' : 'Pick a video to watch it.'}
              </p>
            </Panel>
          )}
        </div>
        <Panel
          title="Recordings"
          meta={videos.data ? `${list.length}` : undefined}
          className="self-start xl:col-span-4"
          bodyClassName="px-0"
        >
          {videos.isError ? (
            <p className="px-4 text-sm text-destructive">{errorMessage(videos.error)}</p>
          ) : list.length === 0 && !videos.isPending ? (
            <p className="px-4 py-6 text-sm text-muted-foreground">
              No videos for this vehicle yet. Turn on video in Mapache Mobile and start a recording.
            </p>
          ) : (
            <VideoList videos={list} selectedId={selected?.id} />
          )}
        </Panel>
      </div>
    </>
  )
}

function VideoList({ videos, selectedId }: { videos: Video[]; selectedId?: string }) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead className="pl-4">Started</TableHead>
          <TableHead className="text-right">Length</TableHead>
          <TableHead className="pr-4 text-right">Format</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {videos.map((v) => (
          <TableRow key={v.id} className={cn('relative', v.id === selectedId && 'bg-panel-raised')}>
            <TableCell className="pl-4">
              <Link
                to="."
                search={{ video: v.id }}
                className="flex items-center gap-2 font-mono text-xs tabular-nums after:absolute after:inset-0"
              >
                {v.recording && <LiveDot className="size-1.5" />}
                {formatDateTime(Date.parse(v.started_at))}
              </Link>
            </TableCell>
            <TableCell className="text-right font-mono text-xs tabular-nums">
              {formatClock(v.duration_us / 1e6)}
            </TableCell>
            <TableCell className="pr-4 text-right font-mono text-xs text-muted-foreground">
              {v.height}p · {v.codec}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

// Video times where footage is missing just before: the program date time
// jumps past where the previous segment ended.
function gapsIn(fragments: Fragment[]): number[] {
  const gaps: number[] = []
  for (let i = 1; i < fragments.length; i++) {
    const prev = fragments[i - 1]
    const pdt = fragments[i].programDateTime
    if (prev.programDateTime != null && pdt != null && pdt - (prev.programDateTime + prev.duration * 1000) > 500) {
      gaps.push(fragments[i].start)
    }
  }
  return gaps
}

// Seconds ready to play past t without another download: the buffer and the
// prefetched segments that continue from it without a hole.
function aheadOf(t: number, ...sources: TimeRange[][]): number {
  const ranges = sources.flat().sort((a, b) => a[0] - b[0])
  let end = t
  for (const [start, stop] of ranges) {
    if (start > end + 0.1) break
    end = Math.max(end, stop)
  }
  return end - t
}

function formatMegabytes(bytes: number) {
  return `${(bytes / (1024 * 1024)).toFixed(0)} MB`
}

function formatSize(bytes: number) {
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function bufferedRanges(media: HTMLVideoElement): TimeRange[] {
  return Array.from({ length: media.buffered.length }, (_, i) => [media.buffered.start(i), media.buffered.end(i)])
}

// hls.js keeps its own 30 s buffer; the prefetcher reaches further and in
// parallel so high-bitrate footage keeps up with playback.
const prefetchOptions = { ahead: 180, maxBytes: 400 * 1024 * 1024, parallel: 3 }

function Player({ orgId, video }: { orgId: string; video: Video }) {
  const media = useRef<HTMLVideoElement>(null)
  const prefetcher = useRef<SegmentPrefetcher | null>(null)
  const [prefetched, setPrefetched] = useState<PrefetchStatus>({ ranges: [], bytes: 0, downloads: [] })
  const frame = useRef<HTMLDivElement>(null)
  const [fragments, setFragments] = useState<Fragment[]>([])
  const [time, setTime] = useState(0)
  const [mediaDuration, setMediaDuration] = useState(0)
  const [buffered, setBuffered] = useState<TimeRange[]>([])
  const [playing, setPlaying] = useState(false)
  const [muted, setMuted] = useState(false)
  const [fullscreen, setFullscreen] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [quality, setQuality] = useState<QualityState>(noQuality)
  const [decoded, setDecoded] = useState<Picture | null>(null)
  const qualityControl = useRef<QualityControl | null>(null)
  const supported = Hls.isSupported()
  const loading = useMediaLoading(media, supported && error === null)

  useEffect(() => {
    const element = media.current
    if (!element || !supported) return
    const segments = new SegmentPrefetcher(prefetchOptions, setPrefetched)
    prefetcher.current = segments
    const hls = new Hls({
      ...startingQuality(),
      startPosition: 0,
      // Played footage is let go sooner so 4K's forward buffer fits the browser's quota.
      backBufferLength: 60,
      fLoader: prefetchingLoader(segments),
      xhrSetup: async (xhr, url) => {
        // Segments are presigned storage URLs that must not carry our token.
        if (new URL(url, window.location.href).origin !== window.location.origin) return
        const token = await accessToken()
        xhr.open('GET', url, true)
        xhr.setRequestHeader('Authorization', `Bearer ${token}`)
      },
    })
    const unfollow = followLevelFragments(hls, (loaded) => {
      setFragments([...loaded])
      segments.setFragments(loaded)
    })
    hls.on(Hls.Events.ERROR, (_, data) => {
      if (data.fatal) setError(`Playback stopped: ${data.details}`)
    })
    const bufferChanged = () => segments.setBuffered(bufferedRanges(element))
    hls.on(Hls.Events.BUFFER_FLUSHED, bufferChanged)
    hls.on(Hls.Events.FRAG_BUFFERED, bufferChanged)
    const control = new QualityControl(hls, setQuality)
    qualityControl.current = control
    hls.loadSource(playlistUrl(orgId, video.id))
    hls.attachMedia(element)
    return () => {
      unfollow()
      control.destroy()
      qualityControl.current = null
      hls.destroy()
      segments.destroy()
      prefetcher.current = null
    }
  }, [orgId, video.id, supported])

  // timeupdate only fires a few times a second, so read the clock every frame while playing.
  useEffect(() => {
    if (!playing) return
    let id = 0
    const tick = () => {
      if (media.current) setTime(media.current.currentTime)
      id = requestAnimationFrame(tick)
    }
    id = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(id)
  }, [playing])

  useEffect(() => {
    const sync = () => setFullscreen(document.fullscreenElement === frame.current)
    document.addEventListener('fullscreenchange', sync)
    return () => document.removeEventListener('fullscreenchange', sync)
  }, [])

  const seek = (t: number) => {
    if (!media.current) return
    media.current.currentTime = Math.max(0, t)
    setTime(media.current.currentTime)
  }
  const togglePlay = () => {
    const el = media.current
    if (!el) return
    if (el.paused) void el.play()
    else el.pause()
  }
  const toggleFullscreen = () => {
    if (document.fullscreenElement) void document.exitFullscreen()
    else void frame.current?.requestFullscreen()
  }
  const last = fragments.at(-1)
  // A playlist still being recorded reports an infinite duration.
  const duration =
    Number.isFinite(mediaDuration) && mediaDuration > 0 ? mediaDuration : last ? last.start + last.duration : 0
  const label = (t: number) => {
    const real = videoToWall(fragments, t)
    return { video: formatClock(t), real: real == null ? null : formatTime(real) }
  }
  const wall = videoToWall(fragments, time)
  const arriving = prefetched.downloads.find(
    (d) => d.state === 'downloading' && d.span && d.span[0] <= time + 0.05 && time + 0.05 < d.span[1],
  )
  const startMs = Date.parse(video.started_at)

  return (
    <>
      <Panel
        title="Player"
        channel={`${video.width}×${video.height} · ${video.codec}`}
        meta={video.recording ? 'recording' : `${video.segments_uploaded} segments`}
      >
        <div
          ref={frame}
          className={cn('flex flex-col overflow-hidden bg-black', fullscreen ? 'h-full w-full' : 'rounded-lg')}
        >
          <div className={cn('relative', fullscreen && 'flex min-h-0 flex-1')}>
            <video
              ref={media}
              playsInline
              onClick={togglePlay}
              onPlay={() => setPlaying(true)}
              onPause={() => setPlaying(false)}
              onVolumeChange={(e) => setMuted(e.currentTarget.muted)}
              onDurationChange={(e) => setMediaDuration(e.currentTarget.duration)}
              onProgress={(e) => {
                const ranges = bufferedRanges(e.currentTarget)
                setBuffered(ranges)
                prefetcher.current?.setBuffered(ranges)
              }}
              onTimeUpdate={(e) => {
                const ranges = bufferedRanges(e.currentTarget)
                setTime(e.currentTarget.currentTime)
                setBuffered(ranges)
                prefetcher.current?.setBuffered(ranges)
                prefetcher.current?.setPosition(e.currentTarget.currentTime)
              }}
              onWaiting={(e) => {
                prefetcher.current?.setBuffered(bufferedRanges(e.currentTarget))
                prefetcher.current?.setPosition(e.currentTarget.currentTime)
              }}
              onSeeking={(e) => prefetcher.current?.seeked(e.currentTarget.currentTime)}
              onSeeked={(e) => setTime(e.currentTarget.currentTime)}
              onResize={(e) => {
                const { videoWidth: width, videoHeight: height } = e.currentTarget
                setDecoded(width > 0 ? { width, height, frameRate: null } : null)
              }}
              className={cn('w-full cursor-pointer bg-black', fullscreen ? 'min-h-0 flex-1' : 'aspect-video')}
            />
            <LoadingOverlay
              show={loading}
              detail={
                arriving && arriving.total ? `${formatSize(arriving.received)} of ${formatSize(arriving.total)}` : null
              }
            />
          </div>
          <div className="px-3 pb-2 text-white">
            <Scrubber
              duration={duration}
              time={time}
              buffered={buffered}
              downloaded={prefetched.ranges}
              downloading={prefetched.downloads.flatMap((d) =>
                d.state === 'downloading' && d.span && d.total
                  ? [{ range: d.span, fraction: d.received / d.total }]
                  : [],
              )}
              gaps={gapsIn(fragments)}
              label={label}
              onSeek={seek}
            />
            <div className="flex items-center gap-1">
              <ControlButton label={playing ? 'Pause' : 'Play'} onClick={togglePlay}>
                {playing ? <Pause /> : <Play />}
              </ControlButton>
              <ControlButton
                label={muted ? 'Unmute' : 'Mute'}
                onClick={() => {
                  if (media.current) media.current.muted = !media.current.muted
                }}
              >
                {muted ? <VolumeX /> : <Volume2 />}
              </ControlButton>
              <span className="ml-2 font-mono text-xs tabular-nums">
                {formatClock(time)} <span className="text-white/50">/ {formatClock(duration)}</span>
              </span>
              <span className="ml-auto font-mono text-xs text-white/70 tabular-nums">
                {wall == null ? '' : `${formatDay(wall)} ${formatTime(wall)}`}
              </span>
              <QualityMenu state={quality} onSelect={(level) => qualityControl.current?.select(level)} />
              <ControlButton label={fullscreen ? 'Exit full screen' : 'Full screen'} onClick={toggleFullscreen}>
                {fullscreen ? <Minimize /> : <Maximize />}
              </ControlButton>
            </div>
          </div>
        </div>
        {!supported && (
          <p className="mt-3 text-sm text-destructive">
            This browser cannot play these videos. Try a recent Chrome, Firefox, Edge, or Safari.
          </p>
        )}
        {error && <p className="mt-3 text-sm text-destructive">{error}</p>}
      </Panel>
      <QualityPanel
        video={video}
        quality={quality}
        playing={quality.picture ?? decoded}
        onSelect={(level) => qualityControl.current?.select(level)}
      />
      <Panel title="Position">
        <StatGrid className="grid-cols-2 md:grid-cols-5">
          <Stat label="Video time" value={formatClock(time)} />
          <Stat
            label="Real time"
            value={wall == null ? '—' : formatTime(wall)}
            hint={wall == null ? undefined : formatDay(wall)}
          />
          <Stat label="Started" value={formatTime(startMs)} hint={formatDay(startMs)} />
          <Stat
            label="Length"
            value={formatClock(video.duration_us / 1e6)}
            hint={
              video.ended_at
                ? `${video.timed_out_at ? 'timed out' : 'ended'} ${formatTime(Date.parse(video.ended_at))}`
                : 'still recording'
            }
          />
          <Stat
            label="Downloaded ahead"
            value={formatClock(aheadOf(time, buffered, prefetched.ranges))}
            hint={`${formatMegabytes(prefetched.bytes)} waiting`}
          />
        </StatGrid>
        <div className="mt-4 grid gap-4 md:grid-cols-2">
          <SeekForm
            label="Go to video time"
            placeholder="1:23.5"
            hint="Minutes and seconds from the start, or h:mm:ss."
            parse={(value) => parseClock(value)}
            onSeek={seek}
          />
          <SeekForm
            label="Go to real time"
            type="datetime-local"
            step="0.001"
            initial={toLocalInput(startMs)}
            hint="The moment on the phone's clock; gaps jump to the next recorded footage."
            parse={(value) => {
              const ms = Date.parse(value)
              return Number.isNaN(ms) ? null : wallToVideo(fragments, ms)
            }}
            onSeek={seek}
          />
        </div>
      </Panel>
      <DownloadsPanel downloads={prefetched.downloads} />
    </>
  )
}

const formatPicture = (p: Picture) => `${p.width}×${p.height}`
const formatFrameRate = (p: Picture) => (p.frameRate ? `${Math.round(p.frameRate * 100) / 100} fps` : undefined)

function QualityPanel({
  video,
  quality,
  playing,
  onSelect,
}: {
  video: Video
  quality: QualityState
  playing: Picture | null
  onSelect: (level: number) => void
}) {
  const source = quality.source ?? { width: video.width, height: video.height, frameRate: null }
  const playingLabel = quality.options.find((o) => o.level === quality.playing)?.label
  const choices = [
    { value: 'auto', label: 'Auto' },
    ...quality.options.map((o) => ({ value: String(o.level), label: o.label })),
  ]
  return (
    <Panel
      title="Quality"
      meta={
        quality.options.length > 0 ? (
          <FilterMenu
            value={quality.selected === -1 ? 'auto' : String(quality.selected)}
            options={choices}
            onChange={(value) => value && onSelect(value === 'auto' ? -1 : Number(value))}
          />
        ) : undefined
      }
    >
      <StatGrid className="grid-cols-1 sm:grid-cols-3">
        <Stat
          label="Source"
          value={formatPicture(source)}
          hint={[formatFrameRate(source), video.codec].filter(Boolean).join(' · ')}
        />
        <Stat
          label="Playing"
          value={playing ? formatPicture(playing) : '—'}
          hint={
            quality.options.length === 0
              ? 'the original, with no lower qualities yet'
              : [playingLabel, playing && formatFrameRate(playing), quality.selected === -1 ? 'auto' : 'picked']
                  .filter(Boolean)
                  .join(' · ')
          }
        />
        <Stat
          label="Connection"
          value={quality.bandwidth ? `${(quality.bandwidth / 1e6).toFixed(1)}` : '—'}
          unit={quality.bandwidth ? 'Mbps' : undefined}
          hint="estimated from recent downloads"
        />
      </StatGrid>
    </Panel>
  )
}

function DownloadState({ state }: { state: Download['state'] }) {
  const {
    icon: Icon,
    label,
    className,
  } = {
    downloading: { icon: LoaderCircle, label: 'Downloading', className: 'animate-spin text-muted-foreground' },
    done: { icon: CircleCheck, label: 'Done', className: 'text-status-good' },
    failed: { icon: OctagonAlert, label: 'Failed', className: 'text-status-critical' },
  }[state]
  return (
    <span className="inline-flex items-center gap-1.5 text-xs font-medium">
      <Icon className={cn('size-3.5 shrink-0', className)} />
      {label}
    </span>
  )
}

function DownloadsPanel({ downloads }: { downloads: Download[] }) {
  const active = downloads.filter((d) => d.state === 'downloading').length
  return (
    <Panel title="Downloads" meta={`${active} in progress`} bodyClassName="px-0">
      {downloads.length === 0 ? (
        <p className="px-4 text-sm text-muted-foreground">Nothing downloading. Footage ahead is already loaded.</p>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="pl-4">Segment</TableHead>
              <TableHead>Status</TableHead>
              <TableHead className="w-1/3">Progress</TableHead>
              <TableHead className="text-right">First byte</TableHead>
              <TableHead className="pr-4 text-right">Speed</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {downloads.map((d) => {
              const fraction = d.total ? Math.min(1, d.received / d.total) : d.state === 'done' ? 1 : 0
              return (
                <TableRow key={d.key}>
                  <TableCell className="pl-4 font-mono text-xs tabular-nums">
                    {d.seq == null ? 'init' : `#${d.seq}`}
                    <span className="ml-2 text-muted-foreground">{d.variant}</span>
                    {d.span && (
                      <span className="ml-2 text-muted-foreground">
                        {formatClock(d.span[0])}–{formatClock(d.span[1])}
                      </span>
                    )}
                  </TableCell>
                  <TableCell>
                    <DownloadState state={d.state} />
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center gap-2">
                      <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-muted">
                        <div className="h-full rounded-full bg-hud" style={{ width: `${fraction * 100}%` }} />
                      </div>
                      <span className="w-28 text-right font-mono text-xs text-muted-foreground tabular-nums">
                        {formatSize(d.received)}
                        {d.total ? ` / ${formatSize(d.total)}` : ''}
                      </span>
                    </div>
                  </TableCell>
                  <TableCell className="text-right font-mono text-xs tabular-nums">
                    {d.firstByteMs == null ? '—' : `${Math.round(d.firstByteMs)} ms`}
                  </TableCell>
                  <TableCell className="pr-4 text-right font-mono text-xs tabular-nums">
                    {d.speed == null ? '—' : `${((d.speed * 8) / 1e6).toFixed(1)} Mbps`}
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      )}
    </Panel>
  )
}

function SeekForm({
  label,
  hint,
  parse,
  onSeek,
  initial = '',
  ...input
}: {
  label: string
  hint: string
  parse: (value: string) => number | null
  onSeek: (t: number) => void
  initial?: string
  type?: string
  step?: string
  placeholder?: string
}) {
  const [value, setValue] = useState(initial)
  const [invalid, setInvalid] = useState(false)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const t = parse(value)
    setInvalid(t == null)
    if (t != null) onSeek(t)
  }
  return (
    <form onSubmit={submit} className="space-y-1.5">
      <label className="text-sm font-medium">{label}</label>
      <div className="flex gap-2">
        <Input
          {...input}
          value={value}
          aria-invalid={invalid}
          onChange={(e) => setValue(e.target.value)}
          className="font-mono tabular-nums"
        />
        <Button type="submit" variant="outline">
          Go
        </Button>
      </div>
      <p className="text-xs text-muted-foreground">{invalid ? 'Enter a time within this video.' : hint}</p>
    </form>
  )
}

function parseClock(value: string): number | null {
  const parts = value.trim().split(':')
  if (parts.length === 0 || parts.length > 3 || parts.some((p) => p === '' || Number.isNaN(Number(p)))) return null
  return parts.reduce((total, p) => total * 60 + Number(p), 0)
}

const pad = (n: number, width = 2) => String(Math.floor(n)).padStart(width, '0')

function formatClock(seconds: number) {
  const s = Math.max(0, seconds)
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const rest = `${pad(s % 60)}.${pad((s % 1) * 10, 1)}`
  return h > 0 ? `${h}:${pad(m)}:${rest}` : `${m}:${rest}`
}

function formatTime(ms: number) {
  const d = new Date(ms)
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}.${pad(d.getMilliseconds(), 3)}`
}

const dayFormat = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', year: 'numeric' })

function formatDay(ms: number) {
  return dayFormat.format(ms)
}

function formatDateTime(ms: number) {
  const d = new Date(ms)
  return `${dayFormat.format(d)} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

function toLocalInput(ms: number) {
  const d = new Date(ms)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}.${pad(d.getMilliseconds(), 3)}`
}
