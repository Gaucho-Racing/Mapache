import { useMemo, useRef } from 'react'
import { Panel } from '@/components/hud/panel'
import { useCanvas } from '../canvas'
import { PANEL_CHROME, spanColor, timeAt, visibleSeries } from '../kit'
import type { Series } from '../query'
import { indexByName, interpolateAt } from '../sample'
import { useFrame } from '../store'
import { fromTime } from '../view'
import { defineWidget, type WidgetProps } from '../widget'

type Params = { title?: string; lateral: string; longitudinal: string; limit?: number }

const DOT = 10

function Friction({ view, params, data, size }: WidgetProps<Params>) {
  const spans = useMemo(
    () =>
      view.spans.map((_, i) => {
        const byName = indexByName<Series>(data.data[i])
        return { lateral: byName.get(params.lateral), longitudinal: byName.get(params.longitudinal) }
      }),
    [view.spans, params, data],
  )
  const side = Math.max(0, Math.min(size.width - 34, size.height - PANEL_CHROME))
  const center = side / 2
  const limit = params.limit ?? 2
  const scale = (center - 8) / limit

  const canvas = useCanvas(side, side, (ctx, color) => {
    ctx.strokeStyle = color('chart-axis')
    ctx.fillStyle = color('subtle-foreground')
    for (let g = 1; g <= limit; g++) {
      ctx.beginPath()
      ctx.arc(center, center, g * scale, 0, 2 * Math.PI)
      ctx.stroke()
      ctx.fillText(`${g} g`, center + 3, center - g * scale - 3)
    }
    ctx.fillStyle = color('chart-grid')
    ctx.fillRect(center, 0, 1, side)
    ctx.fillRect(0, center, side, 1)
    spans.forEach(({ lateral, longitudinal }, i) => {
      if (!lateral || !longitudinal) return
      const plain = color(spanColor(i))
      const selected = color('hud')
      const shift = fromTime(view, view.spans[i], 0)
      let j = 0
      for (let k = 0; k < lateral.ts.length; k++) {
        const t = lateral.ts[k]
        while (j + 1 < longitudinal.ts.length && longitudinal.ts[j + 1] <= t) j++
        const x = lateral.value[k]
        const y = longitudinal.value[j]
        if (Number.isNaN(x) || Number.isNaN(y) || t + shift < view.view[0] || t + shift > view.view[1]) continue
        const isSelected = view.selection.some(([a, b]) => t + shift >= a && t + shift <= b)
        ctx.globalAlpha = isSelected ? 0.9 : 0.4
        ctx.fillStyle = isSelected ? selected : plain
        ctx.fillRect(center + x * scale - 1, center - y * scale - 1, 2, 2)
      }
    })
    ctx.globalAlpha = 1
  })

  const root = useRef<HTMLDivElement>(null)
  const dots = useRef<(HTMLSpanElement | null)[]>([])
  useFrame((frame) => {
    spans.forEach(({ lateral, longitudinal }, i) => {
      const dot = dots.current[i]
      if (!dot) return
      const t = timeAt(view, i, frame.at)
      const x = lateral && t !== null ? interpolateAt(lateral, t) : null
      const y = longitudinal && t !== null ? interpolateAt(longitudinal, t) : null
      dot.style.visibility = x === null || y === null ? 'hidden' : 'visible'
      if (x === null || y === null) return
      dot.style.transform = `translate(${center + x * scale - DOT / 2}px, ${center - y * scale - DOT / 2}px)`
    })
  }, root)

  return (
    <Panel
      title={params.title || 'Friction circle'}
      meta={data.error ? 'Data unavailable' : undefined}
      className="h-full"
    >
      <div ref={root} className="relative mx-auto" style={{ width: side, height: side }}>
        <canvas
          ref={canvas}
          style={{ width: side, height: side }}
          role="img"
          aria-label="Lateral against longitudinal acceleration"
        />
        {view.spans.map((span, i) => (
          <span
            key={span.id}
            ref={(el) => {
              dots.current[i] = el
            }}
            className="invisible absolute top-0 left-0 rounded-full border-2 border-panel"
            style={{
              width: DOT,
              height: DOT,
              background: view.spans.length > 1 ? `var(--${spanColor(i)})` : 'var(--hud)',
            }}
          />
        ))}
      </div>
    </Panel>
  )
}

export const friction = defineWidget<Params>({
  id: 'gr.friction',
  version: '1.0.0',
  name: 'Friction circle',
  summary: 'Lateral against longitudinal g for the visible window.',
  params: {
    type: 'object',
    required: ['lateral', 'longitudinal'],
    properties: {
      title: { type: 'string', title: 'Title' },
      lateral: { type: 'string', format: 'signal', title: 'Lateral acceleration' },
      longitudinal: { type: 'string', format: 'signal', title: 'Longitudinal acceleration' },
      limit: { type: 'number', title: 'Scale (g)', minimum: 0.5, maximum: 10, default: 2 },
    },
  },
  defaults: { lateral: 'imu.accel_lat', longitudinal: 'imu.accel_long' },
  size: { w: 3, h: 4 },
  watch: ['spans', 'domain', 'view', 'selection'],
  data: (view, params) => visibleSeries(view, [params.lateral, params.longitudinal]),
  Component: Friction,
})
