import { useMemo, useRef, useState } from 'react'
import { niceTicks } from '@/components/charts/scale'
import { Panel } from '@/components/hud/panel'
import { cn } from '@/lib/utils'
import { useCanvas } from '../canvas'
import { formatLap, PANEL_CHROME, spanColor, timeAt } from '../kit'
import type { Delta as DeltaResult, DeltaCurve } from '../query'
import { indexAt } from '../sample'
import { useFrame } from '../store'
import { PLOT, plotWidth } from '../plot'
import { fromTime, sessionTimes } from '../view'
import { defineWidget, type WidgetProps } from '../widget'

type Params = { title?: string }

const BARS = 34
const HEADER = 22
const AXIS = 16

const duration = (c: DeltaCurve) => c.t1 - c.t0
const signed = (s: number) => `${s >= 0 ? '+' : '−'}${Math.abs(s).toFixed(2)}`

function DeltaWidget({ view, params, data, size, emit }: WidgetProps<Params>) {
  const result = data.data[0] as DeltaResult | null | undefined
  const curves = useMemo(() => result?.curves ?? [], [result])
  const [current, setCurrent] = useState<number | null>(null)
  const reference = curves.find((c) => c.lap === result?.reference)

  // Overlaid laps are each compared with the first one. Otherwise it is the
  // lap under the cursor against the fastest, or the runner-up on the fastest.
  const shown = useMemo(() => {
    const overlaid = view.spans.flatMap((s, i) => {
      const curve = curves.find((c) => c.t0 === s.t0 && c.t1 === s.t1)
      return curve ? [{ curve, span: i }] : []
    })
    if (view.spans.length > 1) return overlaid.filter((o) => o.curve !== reference)
    const others = curves.filter((c) => c !== reference)
    const runnerUp = others.length ? others.reduce((a, b) => (duration(b) < duration(a) ? b : a)) : undefined
    const curve = others.find((c) => c.lap === current) ?? runnerUp
    return curve ? [{ curve, span: 0 }] : []
  }, [view.spans, curves, reference, current])

  const width = size.width - 34
  const height = size.height - PANEL_CHROME - BARS - HEADER
  const x = (progress: number) => PLOT.left + progress * plotWidth(width)

  const canvas = useCanvas(width, height, (ctx, color) => {
    let [lo, hi] = [0, 0]
    for (const { curve } of shown) for (const s of curve.seconds) [lo, hi] = [Math.min(lo, s), Math.max(hi, s)]
    const pad = (hi - lo) * 0.1 || 0.5
    ;[lo, hi] = [lo - pad, hi + pad]
    const bottom = height - AXIS
    const y = (s: number) => bottom - ((s - lo) / (hi - lo)) * bottom
    ctx.textBaseline = 'middle'
    ctx.textAlign = 'right'
    for (const tick of niceTicks(lo, hi, 3)) {
      if (tick < lo || tick > hi) continue
      ctx.fillStyle = color(tick === 0 ? 'chart-axis' : 'chart-grid')
      ctx.fillRect(PLOT.left, y(tick), plotWidth(width), 1)
      ctx.fillStyle = color('subtle-foreground')
      ctx.fillText(tick.toFixed(1), PLOT.left - 6, y(tick))
    }
    ctx.textAlign = 'center'
    for (const p of [0.25, 0.5, 0.75]) ctx.fillText(`${p * 100}%`, x(p), height - 6)
    ctx.lineWidth = 1.5
    for (const { curve, span } of shown) {
      ctx.strokeStyle = color(spanColor(span))
      ctx.beginPath()
      curve.progress.forEach((p, i) =>
        i ? ctx.lineTo(x(p), y(curve.seconds[i])) : ctx.moveTo(x(p), y(curve.seconds[i])),
      )
      ctx.stroke()
    }
  })

  const root = useRef<HTMLDivElement>(null)
  const line = useRef<HTMLDivElement>(null)
  const readouts = useRef<(HTMLElement | null)[]>([])
  useFrame((frame) => {
    const at = timeAt(view, 0, frame.at)
    if (view.spans.length === 1) {
      const lap = at === null ? undefined : curves.find((c) => at >= c.t0 && at < c.t1)
      if (lap && lap.lap !== current) setCurrent(lap.lap)
    }
    let placed = false
    shown.forEach(({ curve, span }, n) => {
      const t = timeAt(view, span, frame.at)
      const i = t === null || t < curve.t0 || t > curve.t1 ? -1 : indexAt(curve.at, t - curve.t0)
      const el = readouts.current[n]
      if (el) el.textContent = i < 0 ? '' : `${signed(curve.seconds[i])} here`
      if (i < 0 || placed || !line.current) return
      placed = true
      line.current.style.transform = `translateX(${x(curve.progress[i])}px)`
    })
    if (line.current) line.current.style.visibility = placed ? 'visible' : 'hidden'
  }, root)

  if (!curves.length)
    return (
      <Panel title={params.title || 'Lap delta'} meta={data.error ? 'Data unavailable' : undefined} className="h-full">
        <p className="text-sm text-muted-foreground">{data.pending ? 'Loading laps…' : 'No laps in this session.'}</p>
      </Panel>
    )

  const fastest = Math.min(...curves.map(duration))
  const widest = Math.max(...curves.map(duration)) - fastest || 1
  return (
    <Panel
      title={params.title || 'Lap delta'}
      meta={reference && `vs lap ${reference.lap} · seconds`}
      className="h-full"
    >
      <div ref={root}>
        <div className="flex gap-4 overflow-hidden font-mono text-[11px] whitespace-nowrap" style={{ height: HEADER }}>
          {shown.map(({ curve, span }, n) => (
            <span key={curve.lap} className="flex items-center gap-1.5 text-muted-foreground">
              <span className="h-0.5 w-2.5" style={{ background: `var(--${spanColor(span)})` }} />
              Lap {curve.lap}
              <b className="text-foreground tabular-nums">{signed(curve.seconds[curve.seconds.length - 1])}</b>
              <span
                className="tabular-nums"
                ref={(el) => {
                  readouts.current[n] = el
                }}
              />
            </span>
          ))}
        </div>
        <div
          className="relative cursor-crosshair"
          style={{ height }}
          onPointerMove={(e) => {
            const first = shown[0]
            if (!first) return
            const box = e.currentTarget.getBoundingClientRect()
            const progress = Math.min(Math.max((e.clientX - box.left - PLOT.left) / plotWidth(width), 0), 1)
            const i = Math.round(progress * (first.curve.at.length - 1))
            const t = Math.min(first.curve.t0 + first.curve.at[i], first.curve.t1 - 1)
            emit({ type: 'hover', x: fromTime(view, view.spans[first.span], t) })
          }}
          onPointerLeave={() => emit({ type: 'hover', x: null })}
        >
          <canvas
            ref={canvas}
            style={{ width, height }}
            role="img"
            aria-label="Running time difference through the lap"
          />
          <div ref={line} className="pointer-events-none invisible absolute inset-y-0 left-0 w-px bg-hud" />
        </div>
        <div
          className="flex items-end gap-0.5 pt-1"
          style={{ height: BARS, paddingLeft: PLOT.left, paddingRight: PLOT.right }}
        >
          {curves.map((c) => {
            const behind = duration(c) - fastest
            return (
              <button
                key={c.lap}
                type="button"
                title={`Lap ${c.lap}: ${formatLap(duration(c))}${c === reference ? ', reference' : ''}`}
                aria-label={`Show lap ${c.lap}`}
                className={cn(
                  'min-w-0 flex-1 rounded-t-sm hover:bg-foreground',
                  behind === 0 ? 'bg-timing-best' : 'bg-muted-foreground/50',
                  c === reference && 'border-b-2 border-foreground',
                )}
                style={{ height: `${100 - (behind / widest) * 80}%` }}
                onClick={() => emit({ type: 'focus', t0: c.t0, t1: c.t1 })}
              />
            )
          })}
        </div>
      </div>
    </Panel>
  )
}

export const delta = defineWidget<Params>({
  id: 'gr.delta',
  version: '1.0.0',
  name: 'Lap delta',
  summary: 'Time gained or lost against a reference lap.',
  params: { type: 'object', properties: { title: { type: 'string', title: 'Title' } } },
  defaults: {},
  size: { w: 5, h: 4 },
  watch: ['spans', 'domain', 'view'],
  data: (view) => {
    const [from, to] = sessionTimes(view)
    return [{ kind: 'delta', from, to, ...(view.spans.length > 1 && { reference: view.spans[0].t0 }) }]
  },
  Component: DeltaWidget,
})
