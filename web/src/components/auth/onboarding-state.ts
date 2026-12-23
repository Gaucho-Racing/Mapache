import { createContext, useContext } from 'react'

export const STEPS = ['profile', 'account', 'verify', 'team'] as const
export type Step = (typeof STEPS)[number]

export type Draft = {
  firstName: string
  lastName: string
  email: string
  orgName: string
  orgSlug: string
  joining: boolean
}

export const EMPTY_DRAFT: Draft = { firstName: '', lastName: '', email: '', orgName: '', orgSlug: '', joining: false }

type Onboarding = {
  draft: Draft
  update: (patch: Partial<Draft>) => void
  step: Step
  setStep: (step: Step) => void
}

export const OnboardingContext = createContext<Onboarding | null>(null)

export function useOnboarding() {
  const context = useContext(OnboardingContext)
  if (!context) throw new Error('useOnboarding must be used inside OnboardingProvider')
  return context
}
