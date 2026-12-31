import type { ReactNode } from 'react'

export function Empty({ children }: { children: ReactNode }) {
  return <div className="flex h-40 items-center justify-center text-sm text-muted-foreground">{children}</div>
}
