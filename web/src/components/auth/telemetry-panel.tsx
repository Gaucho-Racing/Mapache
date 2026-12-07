import { useEffect, useState, type ReactNode } from 'react'
import { TrackMap } from '@/components/dashboard/track-map'
import { lastSeconds, live, sectors, speed } from '@/components/dashboard/mock-data'
import { ShiftLights } from '@/components/hud/instruments'
import { TimingValue } from '@/components/hud/timing'

const recent = lastSeconds(speed, 60)
const sectorTimings = sectors.map((s) => s.timing)

function useTick(ms: number) {
  const [tick, setTick] = useState(0)
  useEffect(() => {
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
    const id = setInterval(() => setTick((t) => t + 1), ms)
    return () => clearInterval(id)
  }, [ms])
  return tick
}

// A looping replay of the mock session, so the sign-in page shows what
// Mapache does before anyone has data of their own.
export function TelemetryPanel() {
  const tick = useTick(60)
  const progress = (0.62 + tick * 0.0025) % 1
  const current = recent[(tick * 3) % recent.length]
  const rpm = live.rpm * (0.8 + 0.2 * Math.abs(Math.sin(tick / 9)))

  return (
    <div aria-hidden className="relative flex h-full flex-col overflow-hidden bg-panel">
      <div className="absolute inset-0 [background-image:linear-gradient(var(--border)_1px,transparent_1px),linear-gradient(90deg,var(--border)_1px,transparent_1px)] [mask-image:radial-gradient(ellipse_at_center,black,transparent_75%)] [background-size:40px_40px]" />
      <div className="absolute -top-32 -left-32 size-[28rem] rounded-full bg-gr-purple/25 blur-[120px]" />
      <div className="absolute -right-24 -bottom-40 size-[26rem] rounded-full bg-gr-pink/20 blur-[120px]" />

      <div className="relative flex justify-end p-8">
        <span className="flex items-center gap-2 rounded-full border bg-background/60 px-3 py-1 font-mono text-[11px] text-status-good backdrop-blur">
          <span className="size-1.5 animate-pulse rounded-full bg-status-good" />
          {live.vehicle} · LIVE
        </span>
      </div>

      <div className="relative flex min-h-0 flex-1 items-center justify-center px-10">
        <div className="w-full max-w-xl">
          <TrackMap progress={progress} sectors={sectorTimings} />
        </div>
      </div>

      <div className="relative space-y-5 p-8">
        <ShiftLights rpm={rpm} max={live.maxRpm} />
        <div className="grid grid-cols-4 gap-px overflow-hidden rounded-xl border bg-border">
          <Cell label="Speed">
            <span className="font-display text-3xl font-bold tabular-nums">{current.toFixed(1)}</span>
            <span className="ml-1 text-xs text-muted-foreground">mph</span>
          </Cell>
          <Cell label="Lap">
            <span className="font-display text-3xl font-bold tabular-nums">{live.lap}</span>
          </Cell>
          <Cell label="Best">
            <TimingValue value={live.bestLap} timing="best" className="font-display text-3xl font-bold" />
          </Cell>
          <Cell label="Delta">
            <span className="font-display text-3xl font-bold text-timing-personal tabular-nums">
              {live.delta.toFixed(2)}
            </span>
          </Cell>
        </div>
        <p className="max-w-md text-sm text-muted-foreground">
          Every channel from the car, live on the pit wall and saved for every lap after.
        </p>
      </div>
    </div>
  )
}

function Cell({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="space-y-1 bg-background/70 px-4 py-3 backdrop-blur">
      <div className="text-xs text-muted-foreground">{label}</div>
      <div className="flex items-baseline">{children}</div>
    </div>
  )
}
