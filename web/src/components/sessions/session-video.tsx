import Hls, { type Fragment } from 'hls.js'
import { Maximize, Minimize, Pause, Play, Volume2, VolumeX } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { FilterMenu } from '@/components/app/filter-menu'
import { Panel } from '@/components/hud/panel'
import { LoadingOverlay } from '@/components/video/loading-overlay'
import { ControlButton, QualityMenu } from '@/components/video/player-controls'
import { useMediaLoading } from '@/hooks/use-media-loading'
import { playlistUrl, videoSpan, videoToWall, wallToVideo, type Video } from '@/lib/media'
import { maxVideoRate, usePlayback, type Playback } from '@/lib/playback'
import { followLevelFragments, startingQuality, noQuality, QualityControl, type QualityState } from '@/lib/quality'
import { accessToken } from '@/lib/session'
import { cn } from '@/lib/utils'

const clockFormat = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit', second: '2-digit' })
const startFormat = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' })

const covers = (v: Video, ms: number) => {
  const [start, end] = videoSpan(v)
  return ms >= start && ms < end
}

// SessionVideo shows the footage at the playhead. While the playhead is inside
// a video and the rate allows it, the video drives the shared clock; otherwise
// it follows the clock by seeking.
export function SessionVideo({
  orgId,
  videos,
  playback,
  restartAt,
  className,
}: {
  orgId: string
  videos: Video[]
  playback: Playback
  restartAt: number
  className?: string
}) {
  const [picked, setPicked] = useState<string | null>(null)
  const videoId = usePlayback(playback, (p) => {
    const chosen = videos.find((v) => v.id === picked)
    if (chosen && covers(chosen, p.time)) return chosen.id
    return videos.find((v) => covers(v, p.time))?.id ?? chosen?.id ?? videos[0].id
  })
  const video = videos.find((v) => v.id === videoId) ?? videos[0]
  const options = videos.map((v) => ({
    value: v.id,
    label: `${startFormat.format(Date.parse(v.started_at))} · ${v.height}p`,
  }))

  return (
    <Panel
      title="Video"
      channel={`${video.width}×${video.height} · ${video.codec}`}
      meta={
        videos.length > 1 ? (
          <FilterMenu
            value={video.id}
            options={options}
            onChange={(id) => {
              if (!id) return
              setPicked(id)
              const next = videos.find((v) => v.id === id)
              if (next && !covers(next, playback.time)) playback.seek(videoSpan(next)[0])
            }}
          />
        ) : undefined
      }
      className={className}
    >
      <Player key={video.id} orgId={orgId} video={video} playback={playback} restartAt={restartAt} />
    </Panel>
  )
}

function coverage(fragments: Fragment[]): [number, number] | null {
  const stamped = fragments.filter((f) => f.programDateTime != null)
  const first = stamped[0]
  const last = stamped.at(-1)
  if (!first || !last) return null
  return [first.programDateTime!, last.programDateTime! + last.duration * 1000]
}

function Player({
  orgId,
  video,
  playback,
  restartAt,
}: {
  orgId: string
  video: Video
  playback: Playback
  restartAt: number
}) {
  const media = useRef<HTMLVideoElement>(null)
  const frame = useRef<HTMLDivElement>(null)
  const [fragments, setFragments] = useState<Fragment[]>([])
  const [muted, setMuted] = useState(true)
  const [fullscreen, setFullscreen] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [quality, setQuality] = useState<QualityState>(noQuality)
  const qualityControl = useRef<QualityControl | null>(null)
  const supported = Hls.isSupported()
  const cover = useMemo(() => coverage(fragments), [fragments])
  const span = cover ?? videoSpan(video)
  const [spanStart, spanEnd] = span

  const playing = usePlayback(playback, (p) => p.playing)
  const rate = usePlayback(playback, (p) => p.rate)
  const inside = usePlayback(playback, (p) => p.time >= spanStart && p.time < spanEnd)
  const native = playing && rate <= maxVideoRate && inside && cover !== null && error === null
  const loading = useMediaLoading(media, supported && error === null && inside && !(playing && rate > maxVideoRate))

  useEffect(() => {
    const element = media.current
    if (!element || !supported) return
    const hls = new Hls({
      ...startingQuality(),
      backBufferLength: 60,
      xhrSetup: async (xhr, url) => {
        // Segments are presigned storage URLs that must not carry our token.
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
    const control = new QualityControl(hls, setQuality)
    qualityControl.current = control
    hls.loadSource(playlistUrl(orgId, video.id))
    hls.attachMedia(element)
    return () => {
      unfollow()
      control.destroy()
      qualityControl.current = null
      hls.destroy()
    }
  }, [orgId, video.id, supported])

  // Faster than the video can play, it only shows frames the clock seeks to,
  // so the smallest rendition keeps up best.
  useEffect(() => qualityControl.current?.setSkimming(playing && rate > maxVideoRate), [playing, rate])

  // Holds the clock while this video is still loading the moment it should show.
  useEffect(() => {
    if (!playing || rate > maxVideoRate || error !== null) return
    const source = () => {
      const element = media.current
      const t = playback.time
      if (t < spanStart || t >= spanEnd) return null
      if (!element || cover === null) return 'hold'
      if (element.ended) return null
      if (element.paused || element.seeking || element.readyState < HTMLMediaElement.HAVE_FUTURE_DATA) return 'hold'
      return videoToWall(fragments, element.currentTime)
    }
    playback.setSource(source)
    return () => playback.clearSource(source)
  }, [playback, playing, rate, error, spanStart, spanEnd, cover, fragments])

  useEffect(() => {
    const element = media.current
    if (!element || cover === null) return
    if (!native) {
      if (!element.paused) element.pause()
      return
    }
    element.playbackRate = rate
    const target = wallToVideo(fragments, playback.time)
    if (target !== null && Math.abs(element.currentTime - target) > 0.3) element.currentTime = target
    element.play().catch(() => playback.setPlaying(false))
  }, [native, rate, cover, fragments, playback])

  useEffect(() => {
    const element = media.current
    if (!element || cover === null) return
    let pending: number | null = null
    let seeks = playback.seeks
    const seekTo = (target: number) => {
      if (element.seeking) {
        pending = target
        return
      }
      if (Math.abs(element.currentTime - target) > 1 / 30) element.currentTime = target
    }
    const onSeeked = () => {
      if (pending === null) return
      const target = pending
      pending = null
      seekTo(target)
    }
    const follow = () => {
      const jumped = playback.seeks !== seeks
      seeks = playback.seeks
      const driving = !element.paused && playback.playing
      if (driving && !jumped) return
      const clamped = Math.min(cover[1] - 1, Math.max(cover[0], playback.time))
      const target = wallToVideo(fragments, clamped)
      if (target !== null) seekTo(target)
    }
    element.addEventListener('seeked', onSeeked)
    const unsubscribe = playback.subscribe(follow)
    follow()
    return () => {
      element.removeEventListener('seeked', onSeeked)
      unsubscribe()
    }
  }, [playback, cover, fragments])

  useEffect(() => {
    const sync = () => setFullscreen(document.fullscreenElement === frame.current)
    document.addEventListener('fullscreenchange', sync)
    return () => document.removeEventListener('fullscreenchange', sync)
  }, [])

  const toggle = () => playback.toggle(restartAt)

  return (
    <>
      <div
        ref={frame}
        className={cn('relative flex flex-col overflow-hidden bg-black', fullscreen ? 'h-full w-full' : 'rounded-lg')}
      >
        <div className={cn('relative', fullscreen && 'flex min-h-0 flex-1')}>
          <video
            ref={media}
            playsInline
            muted={muted}
            onClick={toggle}
            onVolumeChange={(e) => setMuted(e.currentTarget.muted)}
            className={cn('w-full cursor-pointer bg-black', fullscreen ? 'min-h-0 flex-1' : 'aspect-video')}
          />
          <LoadingOverlay show={loading} />
        </div>
        {!inside && (
          <div className="pointer-events-none absolute inset-x-0 top-0 flex aspect-video items-center justify-center bg-black/60 text-sm text-white/80">
            No footage at this moment
          </div>
        )}
        <Scrubber playback={playback} span={span} />
        <div className="flex items-center gap-1 px-2 pb-1 text-white">
          <ControlButton label={playing ? 'Pause' : 'Play'} onClick={toggle}>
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
          <VideoClock playback={playback} span={span} />
          <span className="ml-auto" />
          <QualityMenu state={quality} onSelect={(level) => qualityControl.current?.select(level)} />
          <ControlButton
            label={fullscreen ? 'Exit full screen' : 'Full screen'}
            onClick={() => {
              if (document.fullscreenElement) void document.exitFullscreen()
              else void frame.current?.requestFullscreen()
            }}
          >
            {fullscreen ? <Minimize /> : <Maximize />}
          </ControlButton>
        </div>
      </div>
      {!supported && (
        <p className="mt-3 text-sm text-destructive">
          This browser cannot play these videos. Try a recent Chrome, Firefox, Edge, or Safari.
        </p>
      )}
      {error && <p className="mt-3 text-sm text-destructive">{error}</p>}
    </>
  )
}

function VideoClock({ playback, span }: { playback: Playback; span: [number, number] }) {
  const second = usePlayback(playback, (p) => Math.floor(Math.min(Math.max(p.time, span[0]), span[1]) / 1000))
  return (
    <span className="ml-2 font-mono text-xs text-white/70 tabular-nums">
      {clockFormat.format(new Date(second * 1000))}
    </span>
  )
}

function Scrubber({ playback, span }: { playback: Playback; span: [number, number] }) {
  const [start, end] = span
  const progress = usePlayback(playback, (p) => Math.min(1, Math.max(0, (p.time - start) / (end - start))))
  const dragging = useRef(false)

  const seek = (event: React.PointerEvent<HTMLDivElement>) => {
    const box = event.currentTarget.getBoundingClientRect()
    const ratio = Math.min(1, Math.max(0, (event.clientX - box.left) / box.width))
    playback.seek(start + ratio * (end - start))
  }

  return (
    <div
      role="slider"
      tabIndex={-1}
      aria-label="Video position"
      aria-valuemin={start}
      aria-valuemax={end}
      aria-valuenow={start + progress * (end - start)}
      className="group relative h-4 cursor-pointer touch-none px-2"
      onPointerDown={(event) => {
        dragging.current = true
        event.currentTarget.setPointerCapture(event.pointerId)
        seek(event)
      }}
      onPointerMove={(event) => dragging.current && seek(event)}
      onPointerUp={() => (dragging.current = false)}
      onPointerCancel={() => (dragging.current = false)}
    >
      <div className="absolute inset-x-2 top-1/2 h-1 -translate-y-1/2 rounded-full bg-white/20 transition-[height] group-hover:h-1.5">
        <div className="h-full rounded-full bg-hud" style={{ width: `${progress * 100}%` }} />
      </div>
      <div
        className="pointer-events-none absolute top-1/2 size-3 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-black bg-hud opacity-0 transition-opacity group-hover:opacity-100"
        style={{ left: `calc(0.5rem + ${progress} * (100% - 1rem))` }}
      />
    </div>
  )
}
