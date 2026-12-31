import { ConnectionState, RemoteVideoTrack, Room, RoomEvent, Track } from 'livekit-client'
import { LoaderCircle, RotateCw, VideoOff, WifiOff } from 'lucide-react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { LiveDot } from '@/components/dashboard/status'
import { Panel } from '@/components/hud/panel'
import { Button } from '@/components/ui/button'
import { errorMessage } from '@/lib/api'
import { watchLive } from '@/lib/media'
import { cn } from '@/lib/utils'

type Phase = 'connecting' | 'waiting' | 'live' | 'reconnecting' | 'failed'

type Feed = { width?: number; height?: number; kbps?: number }

function useLiveRoom(orgId: string, vehicleId: string) {
  const video = useRef<HTMLVideoElement>(null)
  const [phase, setPhase] = useState<Phase>('connecting')
  const [error, setError] = useState<string>()
  const [feed, setFeed] = useState<Feed>({})
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const el = video.current
    const room = new Room({ adaptiveStream: true, dynacast: true })
    let track: RemoteVideoTrack | undefined
    let cancelled = false

    const show = (next?: RemoteVideoTrack) => {
      if (track && el) track.detach(el)
      track = next
      if (track && el) track.attach(el)
      setPhase(track ? 'live' : 'waiting')
      if (!track) setFeed({})
    }
    const pickTrack = () => {
      for (const participant of room.remoteParticipants.values()) {
        for (const publication of participant.videoTrackPublications.values()) {
          if (publication.track instanceof RemoteVideoTrack) return publication.track
        }
      }
      return undefined
    }

    room
      .on(RoomEvent.TrackSubscribed, (subscribed) => {
        if (subscribed.kind === Track.Kind.Video && subscribed instanceof RemoteVideoTrack) show(subscribed)
      })
      .on(RoomEvent.TrackUnsubscribed, (unsubscribed) => {
        if (unsubscribed === track) show(pickTrack())
      })
      .on(RoomEvent.ConnectionStateChanged, (state) => {
        if (state === ConnectionState.Reconnecting || state === ConnectionState.SignalReconnecting) {
          setPhase('reconnecting')
        } else if (state === ConnectionState.Connected) {
          show(pickTrack())
        }
      })
      .on(RoomEvent.Disconnected, () => {
        if (cancelled) return
        show(undefined)
        setError('The connection to the live stream closed.')
        setPhase('failed')
      })

    watchLive(orgId, vehicleId)
      .then(({ url, token }) => {
        if (cancelled) return
        return room.connect(url, token).then(() => {
          if (!cancelled) show(pickTrack())
        })
      })
      .catch((err: unknown) => {
        if (cancelled) return
        setError(errorMessage(err))
        setPhase('failed')
      })

    const stats = setInterval(() => {
      if (!track) return
      setFeed({ width: el?.videoWidth, height: el?.videoHeight, kbps: track.currentBitrate / 1000 })
    }, 1000)

    return () => {
      cancelled = true
      clearInterval(stats)
      if (track && el) track.detach(el)
      void room.disconnect()
    }
  }, [orgId, vehicleId, attempt])

  const retry = () => {
    setError(undefined)
    setPhase('connecting')
    setAttempt((n) => n + 1)
  }

  return { video, phase, error, feed, retry }
}

export function LiveCamera({ orgId, vehicleId, className }: { orgId: string; vehicleId: string; className?: string }) {
  const room = useLiveRoom(orgId, vehicleId)
  return (
    <Panel
      title="Camera"
      channel={feedChannel(room.feed)}
      meta={<PhaseLabel phase={room.phase} />}
      className={className}
    >
      <Screen room={room} className="aspect-video rounded-lg border" />
    </Panel>
  )
}

// LiveFeed is the camera without its panel, for dashboard widgets.
export function LiveFeed({ orgId, vehicleId, className }: { orgId: string; vehicleId: string; className?: string }) {
  const room = useLiveRoom(orgId, vehicleId)
  return (
    <Screen room={room} className={className}>
      <span className="absolute top-2 left-2 rounded-md bg-black/60 px-2 py-1">
        <PhaseLabel phase={room.phase} onDark />
      </span>
    </Screen>
  )
}

function Screen({
  room,
  className,
  children,
}: {
  room: ReturnType<typeof useLiveRoom>
  className?: string
  children?: ReactNode
}) {
  return (
    <div className={cn('relative overflow-hidden bg-black', className)}>
      <video ref={room.video} autoPlay playsInline muted className="size-full object-contain" />
      {room.phase !== 'live' && (
        <div className="absolute inset-0 flex flex-col items-center justify-center gap-3 bg-panel-raised p-6 text-center">
          <Placeholder phase={room.phase} error={room.error} />
          {room.phase === 'failed' && (
            <Button variant="outline" size="sm" onClick={room.retry}>
              <RotateCw />
              Try again
            </Button>
          )}
        </div>
      )}
      {room.phase === 'live' && children}
    </div>
  )
}

function feedChannel({ width, height, kbps }: Feed) {
  if (!width || !height) return undefined
  const rate = kbps ? ` · ${kbps >= 1000 ? `${(kbps / 1000).toFixed(1)} Mbps` : `${Math.round(kbps)} kbps`}` : ''
  return `${width}×${height}${rate}`
}

function PhaseLabel({ phase, onDark }: { phase: Phase; onDark?: boolean }) {
  switch (phase) {
    case 'live':
      return (
        <span
          className={cn(
            'inline-flex items-center gap-1.5 text-xs font-medium',
            onDark ? 'text-white' : 'text-foreground',
          )}
        >
          <LiveDot className="size-1.5" />
          Live
        </span>
      )
    case 'reconnecting':
      return (
        <span className="inline-flex items-center gap-1.5 text-xs font-medium text-foreground">
          <WifiOff className="size-3.5 text-status-warning" />
          Reconnecting
        </span>
      )
    case 'failed':
      return (
        <span className="inline-flex items-center gap-1.5 text-xs font-medium text-foreground">
          <WifiOff className="size-3.5 text-status-critical" />
          Disconnected
        </span>
      )
    case 'connecting':
      return (
        <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
          <LoaderCircle className="size-3.5 animate-spin" />
          Connecting
        </span>
      )
    default:
      return <span className="text-xs text-muted-foreground">Off air</span>
  }
}

function Placeholder({ phase, error }: { phase: Phase; error?: string }) {
  if (phase === 'connecting' || phase === 'reconnecting') {
    return <LoaderCircle className="size-5 animate-spin text-muted-foreground" />
  }
  if (phase === 'failed') {
    return (
      <div className="space-y-1">
        <p className="text-sm font-medium">Couldn't load the live camera</p>
        <p className="text-xs text-muted-foreground">{error}</p>
      </div>
    )
  }
  return (
    <>
      <div className="flex size-10 items-center justify-center rounded-xl border bg-panel">
        <VideoOff className="size-4 text-muted-foreground" />
      </div>
      <div className="space-y-1">
        <p className="text-sm font-medium">No camera is streaming</p>
        <p className="text-xs text-muted-foreground">
          Start recording with Live video on in the Mapache app and it shows up here.
        </p>
      </div>
    </>
  )
}
