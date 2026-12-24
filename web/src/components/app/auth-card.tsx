import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { ThemeToggle } from '@/components/app/theme-toggle'

export function AuthCard({
  title,
  description,
  children,
  footer,
  plain,
}: {
  title: string
  description?: ReactNode
  children: ReactNode
  footer?: ReactNode
  plain?: boolean
}) {
  return (
    <div className="relative flex min-h-svh flex-col">
      <div
        aria-hidden
        className="absolute inset-x-0 -top-48 -z-10 mx-auto h-96 max-w-3xl rounded-full bg-linear-to-r from-gr-pink/15 to-gr-purple/15 blur-3xl"
      />
      <header className="flex h-14 items-center justify-between px-4 sm:px-6">
        <Link to="/" className="flex items-center gap-2.5">
          <img src="/mapache.png" alt="" className="h-7 w-auto" />
          <span className="font-display text-[28px] leading-none font-bold">Mapache</span>
        </Link>
        <ThemeToggle />
      </header>
      <main className="flex flex-1 items-start justify-center px-4 pt-[12vh] pb-16">
        <div className="w-full max-w-sm space-y-6">
          <div className="space-y-1.5">
            <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
            {description && <p className="text-sm text-muted-foreground">{description}</p>}
          </div>
          {plain ? children : <div className="rounded-xl border bg-panel p-6 shadow-xs">{children}</div>}
          {footer && <p className="text-center text-sm text-muted-foreground">{footer}</p>}
        </div>
      </main>
    </div>
  )
}
