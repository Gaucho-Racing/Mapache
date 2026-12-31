import { useEffect, useLayoutEffect, useRef, useState, type ComponentType } from 'react'
import { cn } from '@/lib/utils'

type Indicator = { left: number; width: number }

export function Segmented<T extends string>({
  value,
  options,
  onChange,
  disabled,
  label,
  className,
}: {
  value: T
  options: { value: T; label: string; icon?: ComponentType<{ className?: string }> }[]
  onChange: (value: T) => void
  disabled?: boolean
  label?: string
  className?: string
}) {
  const ref = useRef<HTMLDivElement>(null)
  const [indicator, setIndicator] = useState<Indicator | null>(null)
  const [animate, setAnimate] = useState(false)
  const signature = options.map((o) => `${o.value}\u0000${o.label}`).join('\u0001')

  useLayoutEffect(() => {
    const root = ref.current
    if (!root) return
    const measure = () => {
      const el = root.querySelector<HTMLElement>('[aria-checked="true"]')
      const next = el ? { left: el.offsetLeft, width: el.offsetWidth } : null
      setIndicator((prev) => (prev?.left === next?.left && prev?.width === next?.width ? prev : next))
    }
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(root)
    return () => observer.disconnect()
  }, [value, signature])

  useEffect(() => {
    const frame = requestAnimationFrame(() => setAnimate(true))
    return () => cancelAnimationFrame(frame)
  }, [])

  return (
    <div
      ref={ref}
      role="radiogroup"
      aria-label={label}
      className={cn('relative flex h-9 rounded-md border bg-muted p-0.5 dark:bg-transparent', className)}
    >
      {indicator && (
        <span
          aria-hidden
          className={cn(
            'absolute inset-y-0.5 left-0 rounded-sm bg-panel shadow-xs ring-1 ring-border dark:bg-muted dark:shadow-none dark:ring-0',
            animate && 'transition-[transform,width] duration-200 ease-out motion-reduce:transition-none',
          )}
          style={{ width: indicator.width, transform: `translateX(${indicator.left}px)` }}
        />
      )}
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={value === o.value}
          disabled={disabled}
          onClick={() => onChange(o.value)}
          className={cn(
            'relative flex flex-1 items-center justify-center gap-1.5 rounded-sm px-3 text-sm whitespace-nowrap text-muted-foreground transition-colors outline-none hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50',
            value === o.value && 'font-medium text-foreground',
            value === o.value && !indicator && 'bg-panel shadow-xs dark:bg-muted dark:shadow-none',
          )}
        >
          {o.icon && <o.icon className="size-3.5 shrink-0" />}
          {o.label}
        </button>
      ))}
    </div>
  )
}
