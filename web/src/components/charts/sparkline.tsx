export function Sparkline({
  values,
  domain,
  color = 'var(--series-1)',
  className,
}: {
  values: number[]
  domain?: [number, number]
  color?: string
  className?: string
}) {
  const [min, max] = domain ?? [Math.min(...values), Math.max(...values)]
  const span = max - min || 1
  const points = values
    .map((v, i) => `${((i / (values.length - 1)) * 100).toFixed(2)},${(100 - ((v - min) / span) * 100).toFixed(2)}`)
    .join(' ')

  return (
    <svg viewBox="0 -4 100 108" preserveAspectRatio="none" className={className} aria-hidden>
      <polyline
        points={points}
        fill="none"
        stroke={color}
        strokeWidth={1.5}
        vectorEffect="non-scaling-stroke"
        strokeLinejoin="round"
      />
    </svg>
  )
}
