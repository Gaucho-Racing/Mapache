import { cn } from '@/lib/utils'

const SHIFT_SEGMENTS = 15

function shiftColor(i: number) {
  if (i < 5) return 'bg-status-good'
  if (i < 10) return 'bg-status-warning'
  if (i < 13) return 'bg-status-critical'
  return 'bg-timing-best'
}

export function ShiftLights({ rpm, max }: { rpm: number; max: number }) {
  const lit = Math.round((rpm / max) * SHIFT_SEGMENTS)
  return (
    <div className="flex gap-1" role="meter" aria-label="Motor speed" aria-valuenow={rpm} aria-valuemax={max}>
      {Array.from({ length: SHIFT_SEGMENTS }, (_, i) => (
        <span key={i} className={cn('h-2 flex-1 skew-x-[-20deg]', i < lit ? shiftColor(i) : 'bg-muted')} />
      ))}
    </div>
  )
}

export function PedalBar({ label, value, color }: { label: string; value: number; color: string }) {
  return (
    <div className="flex h-full flex-col items-center gap-2">
      <span className="font-mono text-xs tabular-nums">{Math.round(value)}</span>
      <div className="relative w-5 flex-1 border bg-muted/50" role="meter" aria-label={label} aria-valuenow={value}>
        <div className="absolute inset-x-0 bottom-0" style={{ height: `${value}%`, background: color }} />
        {[25, 50, 75].map((tick) => (
          <span key={tick} className="absolute inset-x-0 h-px bg-panel/80" style={{ bottom: `${tick}%` }} />
        ))}
      </div>
      <span className="label-mono">{label}</span>
    </div>
  )
}

export function SegmentMeter({ value, segments = 20 }: { value: number; segments?: number }) {
  const lit = Math.round((value / 100) * segments)
  return (
    <div className="flex h-3 gap-[2px]" role="meter" aria-valuenow={value} aria-valuemax={100}>
      {Array.from({ length: segments }, (_, i) => (
        <span key={i} className={cn('flex-1', i < lit ? 'bg-foreground' : 'bg-muted')} />
      ))}
    </div>
  )
}

export function Readout({
  label,
  value,
  unit,
  size = 'md',
  className,
}: {
  label: string
  value: string
  unit?: string
  size?: 'sm' | 'md' | 'xl'
  className?: string
}) {
  return (
    <div className={cn('flex flex-col gap-1', className)}>
      <span className="label-mono">{label}</span>
      <span
        className={cn(
          'font-display leading-none font-semibold tracking-tight tabular-nums',
          size === 'xl' && 'text-7xl md:text-8xl',
          size === 'md' && 'text-3xl',
          size === 'sm' && 'text-xl',
        )}
      >
        {value}
        {unit && (
          <span className="ml-1.5 font-mono text-xs font-normal tracking-widest text-muted-foreground uppercase">
            {unit}
          </span>
        )}
      </span>
    </div>
  )
}

export function TractionCircle({ points, limit = 1.5 }: { points: { lat: number; long: number }[]; limit?: number }) {
  const size = 120
  const r = size / 2 - 6
  const c = size / 2
  const at = (p: { lat: number; long: number }) => ({ x: c + (p.lat / limit) * r, y: c - (p.long / limit) * r })
  const current = at(points[points.length - 1])
  return (
    <svg viewBox={`0 0 ${size} ${size}`} className="size-full" role="img" aria-label="Traction circle">
      {[1, 0.66, 0.33].map((f) => (
        <circle key={f} cx={c} cy={c} r={r * f} fill="none" className="stroke-chart-grid" />
      ))}
      <line x1={c - r} x2={c + r} y1={c} y2={c} className="stroke-chart-grid" />
      <line x1={c} x2={c} y1={c - r} y2={c + r} className="stroke-chart-grid" />
      <polyline
        points={points.map((p) => `${at(p).x.toFixed(1)},${at(p).y.toFixed(1)}`).join(' ')}
        fill="none"
        className="stroke-series-1"
        strokeWidth={1.25}
        strokeOpacity={0.55}
        strokeLinejoin="round"
      />
      <circle cx={current.x} cy={current.y} r={4} className="fill-hud stroke-panel" strokeWidth={2} />
    </svg>
  )
}
