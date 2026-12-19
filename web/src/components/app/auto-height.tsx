import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'

export function AutoHeight({ children }: { children: ReactNode }) {
  const inner = useRef<HTMLDivElement>(null)
  const [height, setHeight] = useState<number>()

  useLayoutEffect(() => {
    const element = inner.current
    if (!element) return
    const observer = new ResizeObserver(([entry]) => setHeight(entry.borderBoxSize[0].blockSize))
    observer.observe(element)
    return () => observer.disconnect()
  }, [])

  return (
    <div className="-m-1 overflow-hidden transition-[height] duration-200 ease-out" style={{ height }}>
      <div ref={inner} className="p-1">
        {children}
      </div>
    </div>
  )
}
