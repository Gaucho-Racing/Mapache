import { useLayoutEffect, useRef, useState } from 'react'
import type { TimingClass } from './mock-data'

const TRACK =
  'M60,150 C20,150 20,95 55,85 L150,58 C190,46 215,30 250,40 C290,52 292,98 258,112 C232,123 205,108 190,124 C176,140 205,168 170,176 C140,183 110,150 60,150 Z'

const SECTOR_BOUNDS: [number, number][] = [
  [0, 0.34],
  [0.34, 0.68],
  [0.68, 1],
]

const timingStroke: Record<TimingClass, string> = {
  best: 'stroke-timing-best',
  personal: 'stroke-timing-personal',
  slower: 'stroke-timing-slower',
}

type Point = { x: number; y: number }

// Draws only [from, to] of a path normalised to pathLength=1.
function span(from: number, to: number) {
  return { pathLength: 1, strokeDasharray: `${to - from} ${1 - (to - from)}`, strokeDashoffset: -from }
}

export function TrackMap({ progress, sectors }: { progress: number; sectors: (TimingClass | null)[] }) {
  const pathRef = useRef<SVGPathElement>(null)
  const [car, setCar] = useState<Point | null>(null)
  const [labels, setLabels] = useState<Point[]>([])

  useLayoutEffect(() => {
    const path = pathRef.current
    if (!path) return
    const length = path.getTotalLength()
    setCar(path.getPointAtLength(length * progress))
    setLabels(SECTOR_BOUNDS.map(([from, to]) => path.getPointAtLength(length * ((from + to) / 2))))
  }, [progress])

  return (
    <svg viewBox="0 0 310 200" className="h-full w-full" role="img" aria-label="Car position on track">
      <path d={TRACK} fill="none" className="stroke-muted" strokeWidth={16} strokeLinejoin="round" />
      <path ref={pathRef} d={TRACK} fill="none" className="stroke-chart-axis" strokeWidth={1.5} />
      {SECTOR_BOUNDS.map(([from, to], i) => {
        const timing = sectors[i]
        return (
          timing && (
            <path
              key={i}
              d={TRACK}
              fill="none"
              className={timingStroke[timing]}
              strokeWidth={3}
              {...span(from + 0.004, to - 0.004)}
            />
          )
        )
      })}
      <path
        d={TRACK}
        fill="none"
        className="stroke-hud"
        strokeWidth={3}
        strokeLinecap="round"
        opacity={0.9}
        {...span(Math.max(0, progress - 0.06), progress)}
      />
      <line x1={60} x2={60} y1={140} y2={160} className="stroke-foreground" strokeWidth={2} strokeDasharray="2 2" />
      {labels.map((p, i) => (
        <text
          key={i}
          x={p.x}
          y={p.y - 14}
          textAnchor="middle"
          className="fill-muted-foreground font-mono text-[9px] tracking-widest"
        >
          S{i + 1}
        </text>
      ))}
      {car && (
        <g>
          <circle cx={car.x} cy={car.y} r={10} className="fill-hud" opacity={0.25}>
            <animate attributeName="r" values="6;13;6" dur="1.6s" repeatCount="indefinite" />
          </circle>
          <circle cx={car.x} cy={car.y} r={4.5} className="fill-hud stroke-panel" strokeWidth={2} />
        </g>
      )}
    </svg>
  )
}
