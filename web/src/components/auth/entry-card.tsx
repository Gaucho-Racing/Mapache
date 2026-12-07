import { UserRound } from 'lucide-react'
import type { ReactNode } from 'react'
import { STEPS, useOnboarding } from '@/components/auth/onboarding-state'
import { initials } from '@/lib/core'
import { slugify } from '@/lib/format'
import { cn } from '@/lib/utils'

export function EntryCard() {
  const { draft, step } = useOnboarding()
  const name = [draft.firstName, draft.lastName].map((s) => s.trim()).filter(Boolean)
  const current = STEPS.indexOf(step)

  return (
    <div aria-hidden className="flex h-full flex-col items-center justify-center px-12">
      <div className="w-full max-w-md space-y-4">
        <p className="font-mono text-xs tracking-widest text-muted-foreground uppercase">Your entry</p>
        <div className="overflow-hidden rounded-2xl border bg-background/80 shadow-2xl shadow-gr-purple/10">
          <div className="h-1 bg-linear-to-r from-gr-purple to-gr-pink" />
          <div className="space-y-8 p-8">
            <div className="flex items-center gap-5">
              <div
                className={cn(
                  'flex size-20 shrink-0 items-center justify-center rounded-2xl transition-colors duration-500',
                  name.length
                    ? 'bg-linear-to-br from-gr-purple to-gr-pink text-white'
                    : 'border border-dashed text-muted-foreground',
                )}
              >
                {name.length ? (
                  <span className="font-display text-3xl font-bold">{initials(name.join(' '))}</span>
                ) : (
                  <UserRound className="size-8" />
                )}
              </div>
              <div className="min-w-0 space-y-1">
                <div className="truncate text-xl leading-tight">
                  <Value value={draft.firstName.trim()} placeholder="First name" />
                </div>
                <div className="truncate font-display text-3xl leading-tight font-bold uppercase">
                  <Value value={draft.lastName.trim()} placeholder="Last name" />
                </div>
              </div>
            </div>

            <dl className="space-y-3 border-t border-dashed pt-6 text-sm">
              <Row label="Email">
                <Value value={draft.email.trim()} placeholder="you@team.com" className="font-mono" />
              </Row>
              <Row label="Team">
                <Value value={draft.joining ? 'Joining by invite' : draft.orgName.trim()} placeholder="Your team" />
              </Row>
              <Row label="URL">
                <span className="font-mono">
                  <span className="text-muted-foreground">{location.host}/</span>
                  <Value value={draft.joining ? '' : slugify(draft.orgSlug)} placeholder="team" />
                </span>
              </Row>
            </dl>
          </div>

          <div className="grid grid-cols-3 gap-3 border-t px-8 py-5">
            {STEPS.map((s, i) => (
              <div key={s} className="space-y-2">
                <div
                  className={cn(
                    'h-1 rounded-full transition-colors duration-500',
                    i < current && 'bg-linear-to-r from-gr-purple to-gr-pink',
                    i === current && 'animate-pulse bg-hud',
                    i > current && 'bg-muted',
                  )}
                />
                <p
                  className={cn(
                    'font-mono text-[11px] tracking-widest uppercase transition-colors',
                    i <= current ? 'text-foreground' : 'text-muted-foreground',
                  )}
                >
                  {s}
                </p>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  )
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[4.5rem_1fr] items-baseline gap-3">
      <dt className="font-mono text-xs tracking-widest text-muted-foreground uppercase">{label}</dt>
      <dd className="truncate">{children}</dd>
    </div>
  )
}

// Fades in when a field goes from empty to filled, not on every keystroke.
function Value({ value, placeholder, className }: { value: string; placeholder: string; className?: string }) {
  return value ? (
    <span key="set" className={cn('animate-in duration-300 fade-in', className)}>
      {value}
    </span>
  ) : (
    <span key="empty" className={cn('text-muted-foreground/50', className)}>
      {placeholder}
    </span>
  )
}
