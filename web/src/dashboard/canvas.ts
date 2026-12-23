import { useEffect, useLayoutEffect, useRef } from 'react'

export type Paint = (ctx: CanvasRenderingContext2D, color: (token: string) => string) => void

const FONT = "10px 'Geist Mono Variable', ui-monospace, monospace"

// Paints after every render of the widget, which only happens when its slice
// of the view, its data or its size changed, and again when the theme flips.
export function useCanvas(width: number, height: number, paint: Paint) {
  const ref = useRef<HTMLCanvasElement>(null)
  const draw = useRef(() => {})
  useLayoutEffect(() => {
    draw.current = () => {
      const canvas = ref.current
      const ctx = canvas?.getContext('2d')
      if (!canvas || !ctx || width <= 0 || height <= 0) return
      const ratio = window.devicePixelRatio || 1
      const w = Math.round(width * ratio)
      const h = Math.round(height * ratio)
      if (canvas.width !== w) canvas.width = w
      if (canvas.height !== h) canvas.height = h
      ctx.setTransform(ratio, 0, 0, ratio, 0, 0)
      ctx.clearRect(0, 0, width, height)
      ctx.font = FONT
      const styles = getComputedStyle(canvas)
      paint(ctx, (token) => styles.getPropertyValue(`--${token}`).trim())
    }
    draw.current()
  })
  useEffect(() => {
    const observer = new MutationObserver(() => draw.current())
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
    return () => observer.disconnect()
  }, [])
  return ref
}
