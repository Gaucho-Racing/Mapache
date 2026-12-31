import { useQuery } from '@tanstack/react-query'
import Hls, { type Fragment } from 'hls.js'
import { Volume2, VolumeX } from 'lucide-react'
import { useContext, useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from 'react'
import { LiveFeed } from '@/components/app/live-camera'
import { LoadingOverlay } from '@/components/video/loading-overlay'
import { CursorContext, type CursorState, type CursorStore } from '@/hooks/use-cursor'
import { useMediaLoading } from '@/hooks/use-media-loading'
import { playlistUrl, videosBetweenQuery, videoSpan, videoToWall, wallToVideo, type Video } from '@/lib/media'
import { maxVideoRate } from '@/lib/playback'
import { followLevelFragments, QualityControl, startingQuality } from '@/lib/quality'
import { accessToken } from '@/lib/session'
import { isLive, resolve, zoneOf, type Timeframe } from '@/lib/timeframe'
import { cn } from '@/lib/utils'

const noop = () => () => {}
const idle: CursorState = { hover: null, playhead: null, playing: false, speed: 1, follow: null }

function useCursorSelect<T>(store: CursorStore | null, select: (s: CursorState) => T): T {
  return useSyncExternalStore(store?.subscribe ?? noop, () => select(store?.get() ?? idle))
}

// The moment the video shows: what the pointer is over, else the playhead,
// else the end of the range, like a value widget's latest reading.
const momentOf = (s: CursorState, end: number) => s.hover ?? s.playhead ?? end

function pick(videos: Video[], t: number): Video | null {
  let best: Video | null = null
  let bestDistance = Infinity
  for (const v of videos) {
    const [start, end] = videoSpan(v)
    const distance = t < start ? start - t : t > end ? t - end : 0
    if (distance < bestDistance) {
      best = v
      bestDistance = distance
    }
  }
  return best
}

export function VideoWidget({
  orgId,
  vehicleId,
  tf,
  tz,
  height,
}: {
  orgId: string
  vehicleId: string
  tf: Timeframe
  tz: string
  height: number
}) {
  const store = useContext(CursorContext)
  const replaying = useCursorSelect(store, (s) => s.playhead !== null)
  const range = useMemo(() => resolve(tf), [tf])

  if (isLive(tf) && !replaying) {
    return (
      <div style={{ height }}>
        <LiveFeed orgId={orgId} vehicleId={vehicleId} className="size-full rounded-lg" />
      </div>
    )
  }
  return <Recorded orgId={orgId} vehicleId={vehicleId} range={range} store={store} tz={tz} height={height} />
}

function Recorded({
  orgId,
  vehicleId,
  range,
  store,
  tz,
  height,
}: {
  orgId: string
  vehicleId: string
  range: { from: number; to: number }
  store: CursorStore | null
  tz: string
  height: number
}) {
  const videos = useQuery(
    videosBetweenQuery(orgId, vehicleId, new Date(range.from).toISOString(), new Date(range.to).toISOString()),
  )
  const list = useMemo(
    () =>
      (videos.data ?? []).filter((v) => {
        const [start, end] = videoSpan(v)
        return end > range.from && start < range.to
      }),
    [videos.data, range],
  )
  const videoId = useCursorSelect(store, (s) => pick(list, momentOf(s, range.to))?.id ?? null)
  const video = list.find((v) => v.id === videoId)

  if (!Hls.isSupported()) {
    return <Message height={height}>This browser can't play these videos.</Message>
  }
  if (!video) {
    return <Message height={height}>{videos.isPending ? 'Loading…' : 'No video in this range.'}</Message>
  }
  return <Player key={video.id} orgId={orgId} video={video} store={store} end={range.to} tz={tz} height={height} />
}

function Message({ height, children }: { height: number; children: ReactNode }) {
  return (
    <div
      className="flex items-center justify-center rounded-lg bg-panel-raised text-sm text-muted-foreground"
      style={{ height }}
    >
      {children}
    </div>
  )
}

// Player follows the dashboard cursor. While a replay plays at a rate video
// can keep up with, the video plays itself and is nudged back when it drifts
// from the playhead; otherwise it seeks to whatever moment is shown.
function Player({
  orgId,
  video,
  store,
  end,
  tz,
  height,
}: {
  orgId: string
  video: Video
  store: CursorStore | null
  end: number
  tz: string
  height: number
}) {
  const media = useRef<HTMLVideoElement>(null)
  const [fragments, setFragments] = useState<Fragment[]>([])
  const [muted, setMuted] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const quality = useRef<QualityControl | null>(null)
  const span = useMemo(() => coverage(fragments) ?? videoSpan(video), [fragments, video])
  const inside = useCursorSelect(store, (s) => {
    if (s.hover === null && s.playhead === null) return true
    const t = momentOf(s, end)
    return t >= span[0] && t < span[1]
  })
  const skimming = useCursorSelect(store, (s) => s.playing && s.speed > maxVideoRate)
  const second = useCursorSelect(store, (s) => Math.floor(momentOf(s, end) / 1000))
  const loading = useMediaLoading(media, error === null && inside)

  useEffect(() => {
    const element = media.current
    if (!element) return
    const hls = new Hls({
      ...startingQuality(),
      backBufferLength: 30,
      xhrSetup: async (xhr, url) => {
        if (new URL(url, window.location.href).origin !== window.location.origin) return
        const token = await accessToken()
        xhr.open('GET', url, true)
        xhr.setRequestHeader('Authorization', `Bearer ${token}`)
      },
    })
    const unfollow = followLevelFragments(hls, (loaded) => setFragments([...loaded]))
    hls.on(Hls.Events.ERROR, (_, data) => {
      if (data.fatal) setError(`Playback stopped: ${data.details}`)
    })
    quality.current = new QualityControl(hls, () => {})
    hls.loadSource(playlistUrl(orgId, video.id))
    hls.attachMedia(element)
    return () => {
      unfollow()
      quality.current?.destroy()
      quality.current = null
      hls.destroy()
    }
  }, [orgId, video.id])

  useEffect(() => quality.current?.setSkimming(skimming), [skimming])

  useEffect(() => {
    const element = media.current
    if (!element || !store || fragments.length === 0) return
    let pending: number | null = null
    let seekStarted = 0
    const seekTo = (target: number) => {
      // A seek the player can't finish, such as one past the last buffered
      // frame, would otherwise hold every later seek behind it.
      if (element.seeking && performance.now() - seekStarted < 1000) {
        pending = target
        return
      }
      if (Math.abs(element.currentTime - target) > 1 / 30) {
        seekStarted = performance.now()
        element.currentTime = target
      }
    }
    const onSeeked = () => {
      if (pending === null) return
      const target = pending
      pending = null
      seekTo(target)
    }
    const follow = () => {
      const s = store.get()
      const t = Math.min(span[1] - 500, Math.max(span[0], momentOf(s, end)))
      const target = wallToVideo(fragments, t)
      if (target === null) return
      const native = s.playing && s.hover === null && s.speed <= maxVideoRate && momentOf(s, end) < span[1]
      if (!native) {
        if (!element.paused) element.pause()
        seekTo(target)
        return
      }
      if (element.playbackRate !== s.speed) element.playbackRate = s.speed
      const shown = videoToWall(fragments, element.currentTime)
      if (shown === null || Math.abs(shown - t) > 500 * s.speed) seekTo(target)
      if (element.paused) element.play().catch(() => {})
    }
    element.addEventListener('seeked', onSeeked)
    const unsubscribe = store.subscribe(follow)
    follow()
    return () => {
      element.removeEventListener('seeked', onSeeked)
      unsubscribe()
    }
  }, [store, fragments, span, end])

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
    <div className="group/video relative overflow-hidden rounded-lg bg-black" style={{ height }}>
      <video ref={media} playsInline muted={muted} className="size-full object-contain" />
      <LoadingOverlay show={loading} />
      {!inside && (
        <div className="absolute inset-0 flex items-center justify-center bg-black/60 text-sm text-white/80">
          No footage at this moment
        </div>
      )}
      {error && <div className="absolute inset-x-0 bottom-0 bg-black/70 px-3 py-2 text-xs text-white/80">{error}</div>}
      <span className="pointer-events-none absolute bottom-2 left-2 rounded-md bg-black/60 px-2 py-1 font-mono text-[11px] text-white/80 tabular-nums">
        {clock.format(second * 1000)}
      </span>
      <button
        type="button"
        aria-label={muted ? 'Unmute' : 'Mute'}
        onClick={() => setMuted((m) => !m)}
        className={cn(
          'absolute right-2 bottom-2 flex size-7 items-center justify-center rounded-md bg-black/60 text-white/80 opacity-0 outline-none group-hover/video:opacity-100 hover:text-white focus-visible:opacity-100 focus-visible:ring-[3px] focus-visible:ring-ring/50',
        )}
      >
        {muted ? <VolumeX className="size-4" /> : <Volume2 className="size-4" />}
      </button>
    </div>
  )
}

function coverage(fragments: Fragment[]): [number, number] | null {
  const stamped = fragments.filter((f) => f.programDateTime != null)
  const first = stamped[0]
  const last = stamped.at(-1)
  if (!first || !last) return null
  return [first.programDateTime!, last.programDateTime! + last.duration * 1000]
}
