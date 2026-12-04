const WIDTH = 480
const HEIGHT = 96
const POINTS = 120

type Trace = {
  label: string
  unit: string
  color: string
  min: number
  max: number
  sample: (t: number) => number
}

const traces: Trace[] = [
  {
    label: 'Speed',
    unit: 'mph',
    color: 'var(--color-gr-pink)',
    min: 0,
    max: 70,
    sample: (t) => 38 + 22 * Math.sin(t * 9) + 6 * Math.sin(t * 31),
  },
  {
    label: 'Motor temp',
    unit: '°C',
    color: 'var(--color-gr-purple)',
    min: 40,
    max: 90,
    sample: (t) => 52 + 24 * t + 3 * Math.sin(t * 23),
  },
  {
    label: 'Pack SoC',
    unit: '%',
    color: 'oklch(0.75 0.15 200)',
    min: 0,
    max: 100,
    sample: (t) => 94 - 31 * t - 1.5 * Math.sin(t * 17),
  },
]

function path(trace: Trace) {
  return Array.from({ length: POINTS }, (_, i) => {
    const t = i / (POINTS - 1)
    const y = (trace.sample(t) - trace.min) / (trace.max - trace.min)
    return `${(t * WIDTH).toFixed(1)},${((1 - y) * HEIGHT).toFixed(1)}`
  }).join(' ')
}

export function TelemetryPreview() {
  return (
    <div className="relative rounded-2xl border bg-card/60 p-5 shadow-2xl shadow-gr-purple/10 backdrop-blur">
      <div className="mb-4 flex items-center justify-between text-sm">
        <span className="font-medium">Endurance run</span>
        <span className="flex items-center gap-2 text-muted-foreground">
          <span className="relative flex size-2">
            <span className="absolute inline-flex size-full animate-ping rounded-full bg-gr-pink opacity-75" />
            <span className="relative inline-flex size-2 rounded-full bg-gr-pink" />
          </span>
          Live
        </span>
      </div>
      <div className="space-y-4">
        {traces.map((trace) => {
          const latest = trace.sample(1)
          return (
            <div key={trace.label} className="grid grid-cols-[6.5rem_1fr] items-center gap-4">
              <div>
                <div className="text-xs text-muted-foreground">{trace.label}</div>
                <div className="font-mono text-lg tabular-nums">
                  {latest.toFixed(trace.unit === '%' ? 0 : 1)}
                  <span className="ml-1 text-xs text-muted-foreground">{trace.unit}</span>
                </div>
              </div>
              <svg
                viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
                preserveAspectRatio="none"
                className="h-14 w-full overflow-visible"
                aria-hidden
              >
                <polyline
                  points={path(trace)}
                  fill="none"
                  stroke={trace.color}
                  strokeWidth={2}
                  strokeLinejoin="round"
                  vectorEffect="non-scaling-stroke"
                />
              </svg>
            </div>
          )
        })}
      </div>
    </div>
  )
}
