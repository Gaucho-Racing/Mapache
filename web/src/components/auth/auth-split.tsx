import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { ThemeToggle } from '@/components/app/theme-toggle'
import { TelemetryPanel } from '@/components/auth/telemetry-panel'

export function AuthSplit({
  title,
  description,
  children,
  footer,
}: {
  title: string
  description: ReactNode
  children: ReactNode
  footer: ReactNode
}) {
  return (
    <div className="grid min-h-svh lg:grid-cols-[1.15fr_1fr]">
      <div className="relative hidden border-r lg:block">
        <Link to="/" className="absolute top-8 left-8 z-10 flex items-center gap-2.5">
          <img src="/mapache.png" alt="" className="h-7 w-auto" />
          <span className="font-display text-[28px] leading-none font-bold">Mapache</span>
        </Link>
        <div className="sticky top-0 h-svh">
          <TelemetryPanel />
        </div>
      </div>
      <div className="flex flex-col">
        <header className="flex h-16 items-center justify-between px-6 lg:justify-end">
          <Link to="/" className="flex items-center gap-2.5 lg:hidden">
            <img src="/mapache.png" alt="" className="h-7 w-auto" />
            <span className="font-display text-[28px] leading-none font-bold">Mapache</span>
          </Link>
          <ThemeToggle />
        </header>
        <main className="flex flex-1 items-center justify-center px-6 pt-8 pb-20">
          <div className="w-full max-w-sm space-y-8">
            <div className="space-y-2">
              <h1 className="text-3xl font-semibold tracking-tight">{title}</h1>
              <p className="text-muted-foreground">{description}</p>
            </div>
            {children}
            <p className="text-center text-sm text-muted-foreground">{footer}</p>
          </div>
        </main>
      </div>
    </div>
  )
}
