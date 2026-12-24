import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { type BuildEnvironment, buildInfo } from '@/lib/build-info'
import { useForceDark } from '@/lib/theme'

const CONTACT_EMAILS: Record<BuildEnvironment, string> = {
  development: 'team@mapache-development.racing',
  staging: 'team@mapache-staging.racing',
  release: 'team@mapache.racing',
}

export const CONTACT_EMAIL = CONTACT_EMAILS[buildInfo.environment]
const YEAR = new Date().getFullYear()

export function LegalPage({ title, updated, children }: { title: string; updated: string; children: ReactNode }) {
  useForceDark()

  return (
    <div className="flex min-h-svh flex-col">
      <header className="border-b">
        <div className="mx-auto flex h-14 max-w-3xl items-center px-4 sm:px-6">
          <Link to="/" className="flex items-center gap-2.5 font-semibold">
            <img src="/mapache.png" alt="" className="h-7 w-auto" />
            <span className="font-display text-[28px] leading-none font-bold">Mapache</span>
          </Link>
        </div>
      </header>

      <main className="mx-auto w-full max-w-3xl flex-1 px-4 py-12 sm:px-6">
        <h1 className="text-3xl font-semibold tracking-tight">{title}</h1>
        <p className="mt-2 text-sm text-muted-foreground">Last updated {updated}</p>
        <div className="mt-8 space-y-8 leading-relaxed text-muted-foreground">{children}</div>
      </main>

      <LegalFooter />
    </div>
  )
}

export function LegalSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-3">
      <h2 className="text-lg font-semibold text-foreground">{title}</h2>
      {children}
    </section>
  )
}

export function LegalList({ children }: { children: ReactNode }) {
  return <ul className="list-disc space-y-2 pl-5 marker:text-muted-foreground/60">{children}</ul>
}

export function ContactLink() {
  return (
    <a href={`mailto:${CONTACT_EMAIL}`} className="text-hud hover:underline">
      {CONTACT_EMAIL}
    </a>
  )
}

export function LegalFooter() {
  return (
    <footer className="border-t">
      <div className="mx-auto flex max-w-6xl flex-col items-center justify-between gap-3 px-4 py-8 text-sm text-muted-foreground sm:flex-row sm:px-6">
        <span>© {YEAR} Gaucho Racing</span>
        <nav className="flex items-center gap-5">
          <Link to="/privacy" className="hover:text-foreground">
            Privacy
          </Link>
          <Link to="/terms" className="hover:text-foreground">
            Terms
          </Link>
          <a
            href="https://github.com/Gaucho-Racing/Mapache"
            target="_blank"
            rel="noreferrer"
            className="hover:text-foreground"
          >
            Source on GitHub
          </a>
        </nav>
      </div>
    </footer>
  )
}
