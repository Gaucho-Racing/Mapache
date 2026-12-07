import type { ReactNode } from 'react'
import { slugify } from '@/lib/format'

export function SlugHint({ value, fallback }: { value: string; fallback: ReactNode }) {
  const slug = slugify(value)
  if (slug === value) return fallback
  if (!slug) return 'Use at least one letter or number.'
  return (
    <>
      Your URL will be <span className="font-mono font-medium text-foreground">{slug}</span>.
    </>
  )
}
