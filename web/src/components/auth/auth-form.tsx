import type { ReactNode } from 'react'
import { STEPS, type Step } from '@/components/auth/onboarding-state'

export function AuthForm({
  step,
  title,
  description,
  children,
  footer,
}: {
  step?: Step
  title: string
  description: ReactNode
  children: ReactNode
  footer?: ReactNode
}) {
  return (
    <div key={title} className="w-full max-w-sm animate-in space-y-8 duration-500 fade-in slide-in-from-bottom-2">
      <div className="space-y-2">
        {step && (
          <p className="font-mono text-xs tracking-widest text-muted-foreground uppercase">
            Step {STEPS.indexOf(step) + 1} of {STEPS.length}
          </p>
        )}
        <h1 className="text-3xl font-semibold tracking-tight">{title}</h1>
        <p className="text-muted-foreground">{description}</p>
      </div>
      {children}
      {footer && <p className="text-center text-sm text-muted-foreground">{footer}</p>}
    </div>
  )
}
