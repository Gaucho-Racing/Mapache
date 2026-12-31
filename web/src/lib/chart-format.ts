export const seriesColors = ['var(--series-1)', 'var(--series-2)', 'var(--series-3)', 'var(--series-4)']

export function domainOf(values: number[]): [number, number] | null {
  let min = Infinity
  let max = -Infinity
  for (const v of values) {
    if (!Number.isFinite(v)) continue
    if (v < min) min = v
    if (v > max) max = v
  }
  if (min === Infinity) return null
  const span = max - min
  const pad = span > Math.abs(max) * 1e-9 ? span * 0.05 : Math.max(1, Math.abs(max) * 0.05)
  return [min - pad, max + pad]
}

export function formatNumber(v: number) {
  if (!Number.isFinite(v)) return '–'
  const a = Math.abs(v)
  if (a >= 1e9 || (a > 0 && a < 1e-3)) return v.toExponential(3)
  return v.toLocaleString(undefined, { maximumFractionDigits: a >= 100 ? 1 : 3 })
}

export function formatAxis(v: number) {
  const a = Math.abs(v)
  if (a >= 1e6 || (a > 0 && a < 1e-3)) return v.toExponential(1)
  return v.toLocaleString(undefined, { maximumFractionDigits: 2 })
}

export function formatStep(ms: number) {
  if (ms < 1000) return `${+ms.toFixed(3)}ms`
  if (ms < 60_000) return `${+(ms / 1000).toFixed(3)}s`
  if (ms < 3_600_000) return `${+(ms / 60_000).toFixed(2)}m`
  return `${+(ms / 3_600_000).toFixed(2)}h`
}
