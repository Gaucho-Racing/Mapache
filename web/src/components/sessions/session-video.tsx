import Hls, { type Fragment } from 'hls.js'
import { Maximize, Minimize, Pause, Play, Volume2, VolumeX } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { FilterMenu } from '@/components/app/filter-menu'
import { Panel } from '@/components/hud/panel'
import { ControlButton } from '@/components/video/player-controls'
import { playlistUrl, videoSpan, videoToWall, wallToVideo, type Video } from '@/lib/media'
import { accessToken } from '@/lib/session'
import { cn } from '@/lib/utils'

const clockFormat = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit', second: '2-digit' })
const startFormat = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' })

// SessionVideo plays the footage at the session's cursor: moving the cursor
// seeks the video, and playing the video moves the cursor.
export function SessionVideo({
  orgId,
  videos,
  at,
  onTime,
  className,
}: {
  orgId: string
  videos: Video[]
  at: number
  onTime: (ms: number) => void
  className?: string
}) {
  const covering = videos.find((v) => {
    const [start, end] = videoSpan(v)
    return at >= start && at <= end
  })
  const [picked, setPicked] = useState<string | null>(null)
  const video = videos.find((v) => v.id === picked) ?? covering ?? videos[0]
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
          <FilterMenu value={video.id} options={options} onChange={(id) => id && setPicked(id)} />
        ) : undefined
      }
      className={className}
    >
      <Player key={video.id} orgId={orgId} video={video} at={at} onTime={onTime} />
    </Panel>
  )
}

function Player({
  orgId,
  video,
  at,
  onTime,
}: {
  orgId: string
  video: Video
  at: number
  onTime: (ms: number) => void
}) {
  const media = useRef<HTMLVideoElement>(null)
  const frame = useRef<HTMLDivElement>(null)
  const [fragments, setFragments] = useState<Fragment[]>([])
  const [playing, setPlaying] = useState(false)
  const [muted, setMuted] = useState(true)
  const [fullscreen, setFullscreen] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const onTimeRef = useRef(onTime)
  const supported = Hls.isSupported()
  const [start, end] = videoSpan(video)
  const outside = at < start || at > end

  useEffect(() => {
    onTimeRef.current = onTime
  }, [onTime])

  useEffect(() => {
    const element = media.current
    if (!element || !supported) return
    const hls = new Hls({
      backBufferLength: 60,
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

  useEffect(() => {
    const element = media.current
    if (!element || playing || fragments.length === 0 || outside) return
    const timer = setTimeout(() => {
      const target = wallToVideo(fragments, at)
      if (target != null && Math.abs(element.currentTime - target) > 0.25) element.currentTime = target
    }, 120)
    return () => clearTimeout(timer)
  }, [at, playing, fragments, outside])

  useEffect(() => {
    if (!playing) return
    let id = 0
    const tick = () => {
      const element = media.current
      const wall = element ? videoToWall(fragments, element.currentTime) : null
      if (wall != null) onTimeRef.current(wall)
      id = requestAnimationFrame(tick)
    }
    id = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(id)
  }, [playing, fragments])

  useEffect(() => {
    const sync = () => setFullscreen(document.fullscreenElement === frame.current)
    document.addEventListener('fullscreenchange', sync)
    return () => document.removeEventListener('fullscreenchange', sync)
  }, [])

  const togglePlay = () => {
    const element = media.current
    if (!element) return
    if (element.paused) void element.play()
    else element.pause()
  }

  return (
    <>
      <div
        ref={frame}
        className={cn('relative flex flex-col overflow-hidden bg-black', fullscreen ? 'h-full w-full' : 'rounded-lg')}
      >
        <video
          ref={media}
          playsInline
          muted={muted}
          onClick={togglePlay}
          onPlay={() => setPlaying(true)}
          onPause={() => setPlaying(false)}
          onVolumeChange={(e) => setMuted(e.currentTarget.muted)}
          className={cn('w-full cursor-pointer bg-black', fullscreen ? 'min-h-0 flex-1' : 'aspect-video')}
        />
        {outside && !playing && (
          <div className="pointer-events-none absolute inset-x-0 top-0 flex aspect-video items-center justify-center bg-black/60 text-sm text-white/80">
            No footage at this moment
          </div>
        )}
        <div className="flex items-center gap-1 px-2 py-1 text-white">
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
          <span className="ml-2 font-mono text-xs text-white/70 tabular-nums">
            {clockFormat.format(new Date(Math.min(Math.max(at, start), end)))}
          </span>
          <span className="ml-auto" />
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
          This browser cannot play these videos. Try a recent Chrome, Firefox, Edge or Safari.
        </p>
      )}
      {error && <p className="mt-3 text-sm text-destructive">{error}</p>}
    </>
  )
}
