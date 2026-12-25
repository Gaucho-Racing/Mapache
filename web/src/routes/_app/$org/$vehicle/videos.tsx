import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import Hls, { type Fragment } from 'hls.js'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { PageHeader } from '@/components/app/page-header'
import { LiveDot } from '@/components/dashboard/status'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useOrg } from '@/hooks/use-org'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { errorMessage } from '@/lib/api'
import { playlistUrl, videosQuery, type Video } from '@/lib/media'
import { accessToken } from '@/lib/session'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/_app/$org/$vehicle/videos')({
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

  return (
    <>
      <PageHeader title="Videos" scope="vehicle" />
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

// Maps between the player's timeline and the wall clock using each segment's
// program date time, so gaps between segments are handled.
function videoToWall(fragments: Fragment[], t: number): number | null {
  const frag = fragments.find((f) => t >= f.start && t < f.start + f.duration) ?? fragments.at(-1)
  if (frag?.programDateTime == null) return null
  return frag.programDateTime + (Math.min(t, frag.start + frag.duration) - frag.start) * 1000
}

function wallToVideo(fragments: Fragment[], ms: number): number | null {
  const stamped = fragments.filter((f) => f.programDateTime != null)
  if (stamped.length === 0) return null
  for (const f of stamped) {
    const start = f.programDateTime!
    if (ms < start) return f.start
    if (ms < start + f.duration * 1000) return f.start + (ms - start) / 1000
  }
  const last = stamped.at(-1)!
  return last.start + last.duration
}

function Player({ orgId, video }: { orgId: string; video: Video }) {
  const media = useRef<HTMLVideoElement>(null)
  const [fragments, setFragments] = useState<Fragment[]>([])
  const [time, setTime] = useState(0)
  const [error, setError] = useState<string | null>(null)
  const supported = Hls.isSupported()

  useEffect(() => {
    const element = media.current
    if (!element || !supported) return
    const hls = new Hls({
      startPosition: 0,
      xhrSetup: async (xhr, url) => {
        // Segments are presigned storage URLs that must not carry our token.
        if (new URL(url, window.location.href).origin !== window.location.origin) return
        const token = await accessToken()
        xhr.open('GET', url, true)
        xhr.setRequestHeader('Authorization', `Bearer ${token}`)
      },
    })
    hls.on(Hls.Events.LEVEL_LOADED, (_, data) => setFragments([...data.details.fragments]))
    hls.on(Hls.Events.ERROR, (_, data) => {
      if (data.fatal) setError(`Playback stopped: ${data.details}`)
    })
    hls.loadSource(playlistUrl(orgId, video.id))
    hls.attachMedia(element)
    return () => hls.destroy()
  }, [orgId, video.id, supported])

  const seek = (t: number) => {
    if (media.current) media.current.currentTime = Math.max(0, t)
  }
  const wall = videoToWall(fragments, time)
  const startMs = Date.parse(video.started_at)

  return (
    <>
      <Panel
        title="Player"
        channel={`${video.width}×${video.height} · ${video.codec}`}
        meta={video.recording ? 'recording' : `${video.segments_uploaded} segments`}
      >
        <video
          ref={media}
          controls
          playsInline
          onTimeUpdate={(e) => setTime(e.currentTarget.currentTime)}
          onSeeked={(e) => setTime(e.currentTarget.currentTime)}
          className="aspect-video w-full rounded-lg bg-black"
        />
        {!supported && (
          <p className="mt-3 text-sm text-destructive">
            This browser cannot play these videos. Try a recent Chrome, Firefox, Edge or Safari.
          </p>
        )}
        {error && <p className="mt-3 text-sm text-destructive">{error}</p>}
      </Panel>
      <Panel title="Position">
        <StatGrid className="grid-cols-2 md:grid-cols-4">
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
            hint={video.ended_at ? `ended ${formatTime(Date.parse(video.ended_at))}` : 'still recording'}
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
    </>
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
