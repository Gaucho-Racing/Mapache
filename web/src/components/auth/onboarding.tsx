import { useCallback, useMemo, useState, type ReactNode } from 'react'
import { EMPTY_DRAFT, OnboardingContext, type Draft, type Step } from '@/components/auth/onboarding-state'

export function OnboardingProvider({ children }: { children: ReactNode }) {
  const [draft, setDraft] = useState<Draft>(EMPTY_DRAFT)
  const [step, setStep] = useState<Step>('profile')
  const update = useCallback((patch: Partial<Draft>) => setDraft((d) => ({ ...d, ...patch })), [])
  const value = useMemo(() => ({ draft, update, step, setStep }), [draft, update, step])
  return <OnboardingContext.Provider value={value}>{children}</OnboardingContext.Provider>
}
