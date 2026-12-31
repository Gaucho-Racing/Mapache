import { useLayoutEffect, useRef, useState } from 'react'

export function linear(domain: [number, number], range: [number, number]) {
  const [d0, d1] = domain
  const [r0, r1] = range
  const span = d1 - d0 || 1
  return (v: number) => r0 + ((v - d0) / span) * (r1 - r0)
}

export function niceTicks(min: number, max: number, count = 4) {
  const rough = (max - min) / count
  if (!Number.isFinite(rough) || rough <= 0) return Number.isFinite(min) ? [min] : []
  const magnitude = 10 ** Math.floor(Math.log10(rough))
  const step = [1, 2, 2.5, 5, 10].map((m) => m * magnitude).find((s) => s >= rough) ?? rough
  const first = Math.floor(min / step) * step
  const ticks: number[] = []
  for (let i = 0; i <= count * 3; i++) {
    const v = first + i * step
    ticks.push(Number(v.toPrecision(12)))
    if (v >= max - step * 1e-9) break
  }
  return ticks
}

const timeSteps = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 10_800, 21_600, 43_200, 86_400].map(
  (s) => s * 1000,
)

// timeTicks are round wall-clock times (in Unix ms) between min and max.
export function timeTicks(min: number, max: number, count = 4) {
  const rough = (max - min) / Math.max(1, count)
  const step = timeSteps.find((s) => s >= rough) ?? timeSteps[timeSteps.length - 1]
  const offset = new Date(min).getTimezoneOffset() * 60_000
  const ticks: number[] = []
  const first = Math.ceil((min - offset) / step) * step + offset
  for (let i = 0; i <= count * 6 && first + i * step <= max; i++) ticks.push(first + i * step)
  return ticks
}

const formats = new Map<string, Intl.DateTimeFormat>()

function clockFormat(seconds: boolean, timeZone?: string) {
  const key = `${seconds}|${timeZone ?? ''}`
  let f = formats.get(key)
  if (!f) {
    f = new Intl.DateTimeFormat(undefined, {
      hour: 'numeric',
      minute: '2-digit',
      ...(seconds ? { second: '2-digit' } : {}),
      timeZone,
    })
    formats.set(key, f)
  }
  return f
}

// tickFormat labels wall-clock ticks, with seconds when the span is short
// enough for ticks to fall within the same minute.
export function tickFormat(min: number, max: number, timeZone?: string) {
  const format = clockFormat(max - min <= 10 * 60_000, timeZone)
  return (ms: number) => format.format(new Date(ms))
}

export function formatClock(seconds: number) {
  const m = Math.floor(seconds / 60)
  const s = Math.floor(seconds % 60)
  return `${m}:${s.toString().padStart(2, '0')}`
}

export function useWidth<T extends HTMLElement>() {
  const ref = useRef<T>(null)
  const [width, setWidth] = useState(0)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const observer = new ResizeObserver(([entry]) => setWidth(entry.contentRect.width))
    observer.observe(el)
    return () => observer.disconnect()
  }, [])
  return [ref, width] as const
}
