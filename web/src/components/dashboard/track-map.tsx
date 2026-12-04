import { useLayoutEffect, useRef, useState } from 'react'

const TRACK =
  'M60,150 C20,150 20,95 55,85 L150,58 C190,46 215,30 250,40 C290,52 292,98 258,112 C232,123 205,108 190,124 C176,140 205,168 170,176 C140,183 110,150 60,150 Z'

const SECTORS = [
  { label: 'S1', at: 0.14 },
  { label: 'S2', at: 0.46 },
  { label: 'S3', at: 0.78 },
]

type Point = { x: number; y: number }

export function TrackMap({ progress }: { progress: number }) {
  const pathRef = useRef<SVGPathElement>(null)
  const [car, setCar] = useState<Point | null>(null)
  const [sectors, setSectors] = useState<Point[]>([])

  useLayoutEffect(() => {
    const path = pathRef.current
    if (!path) return
    const length = path.getTotalLength()
    setCar(path.getPointAtLength(length * progress))
    setSectors(SECTORS.map((s) => path.getPointAtLength(length * s.at)))
  }, [progress])

  return (
    <svg viewBox="0 0 310 200" className="h-full w-full" role="img" aria-label="Car position on track">
      <path d={TRACK} fill="none" className="stroke-muted" strokeWidth={14} strokeLinejoin="round" />
      <path ref={pathRef} d={TRACK} fill="none" className="stroke-chart-axis" strokeWidth={2} strokeLinejoin="round" />
      <line x1={60} x2={60} y1={142} y2={158} className="stroke-foreground" strokeWidth={2} />
      {sectors.map((p, i) => (
        <text
          key={SECTORS[i].label}
          x={p.x}
          y={p.y - 12}
          textAnchor="middle"
          className="fill-muted-foreground text-[10px]"
        >
          {SECTORS[i].label}
        </text>
      ))}
      {car && (
        <g>
          <circle cx={car.x} cy={car.y} r={10} className="fill-series-1" opacity={0.2}>
            <animate attributeName="r" values="6;12;6" dur="2s" repeatCount="indefinite" />
          </circle>
          <circle cx={car.x} cy={car.y} r={5} className="fill-series-1 stroke-card" strokeWidth={2} />
        </g>
      )}
    </svg>
  )
}
