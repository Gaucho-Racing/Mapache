import { useRef } from 'react'

// Dialogs animate out after open turns false; keep showing what they showed
// while open instead of the cleared selection that closed them. Reading the
// ref during render is safe: it only changes on renders where open is true.
export function useWhileOpen<T>(open: boolean, value: T): T {
  const kept = useRef(value)
  /* oxlint-disable react/refs */
  if (open) kept.current = value
  return open ? value : kept.current
  /* oxlint-enable react/refs */
}
