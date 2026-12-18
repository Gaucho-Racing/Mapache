import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link, createFileRoute, redirect, useNavigate } from '@tanstack/react-router'
import { ArrowLeft, ArrowRight, Check } from 'lucide-react'
import { useEffect, useState } from 'react'
import { AuthForm } from '@/components/auth/auth-form'
import { useOnboarding } from '@/components/auth/onboarding-state'
import { PasswordStrength } from '@/components/auth/password-strength'
import { brandButton, brandLink } from '@/components/auth/styles'
import { Field, FormError } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { register } from '@/lib/auth'
import { useSaveProfile } from '@/lib/core'
import { redirectSearch, safeRedirect } from '@/lib/redirect'
import { isSignedIn } from '@/lib/session'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/_auth/register')({
  validateSearch: redirectSearch,
  beforeLoad: ({ search }) => {
    if (isSignedIn()) throw redirect({ href: safeRedirect(search.redirect) })
  },
  component: Register,
})

function Register() {
  const { step, setStep } = useOnboarding()

  useEffect(() => {
    if (step === 'team') setStep('profile')
  }, [step, setStep])

  return step === 'account' ? <AccountStep /> : <ProfileStep />
}

function SignInFooter() {
  const search = Route.useSearch()
  return (
    <>
      Already have an account?{' '}
      <Link to="/login" search={search} className={brandLink}>
        Sign in
      </Link>
    </>
  )
}

function ProfileStep() {
  const { draft, update, setStep } = useOnboarding()
  const [error, setError] = useState<string | null>(null)

  return (
    <AuthForm
      step="profile"
      title="Create your account"
      description="Start with your name. It's shown to everyone in your organizations."
      footer={<SignInFooter />}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          if (!draft.firstName.trim() || !draft.lastName.trim()) {
            setError('Enter your first and last name')
            return
          }
          setStep('account')
        }}
      >
        <div className="grid grid-cols-2 gap-3">
          <Field label="First name">
            <Input
              className="h-10"
              value={draft.firstName}
              onChange={(e) => update({ firstName: e.target.value })}
              autoComplete="given-name"
              autoFocus
              maxLength={100}
            />
          </Field>
          <Field label="Last name">
            <Input
              className="h-10"
              value={draft.lastName}
              onChange={(e) => update({ lastName: e.target.value })}
              autoComplete="family-name"
              maxLength={100}
            />
          </Field>
        </div>
        <FormError error={error} />
        <Button type="submit" className={brandButton}>
          Continue <ArrowRight />
        </Button>
      </form>
    </AuthForm>
  )
}

function AccountStep() {
  const search = Route.useSearch()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { draft, update, setStep } = useOnboarding()
  const saveProfile = useSaveProfile()
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [mismatch, setMismatch] = useState(false)
  const signUp = useMutation({
    mutationFn: async (password: string) => {
      await register(draft.email.trim(), password)
      queryClient.clear()
      // A failed save is picked up again by the profile check on /welcome.
      await saveProfile
        .mutateAsync({ first_name: draft.firstName.trim(), last_name: draft.lastName.trim() })
        .catch(() => {})
    },
    onSuccess: () => navigate({ to: '/welcome', search, replace: true }),
  })

  return (
    <AuthForm
      step="account"
      title="Set up your sign-in"
      description="You'll use these to sign in to Mapache."
      footer={<SignInFooter />}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          if (password !== confirm) {
            setMismatch(true)
            return
          }
          signUp.mutate(password)
        }}
      >
        <Field label="Email">
          <Input
            className="h-10"
            value={draft.email}
            onChange={(e) => update({ email: e.target.value })}
            placeholder="you@team.com"
            type="email"
            autoComplete="email"
            autoFocus
          />
        </Field>
        <Field label="Password">
          <Input
            className="h-10"
            type="password"
            value={password}
            onChange={(e) => {
              setPassword(e.target.value)
              setMismatch(false)
            }}
            autoComplete="new-password"
            maxLength={256}
          />
          <PasswordStrength password={password} />
        </Field>
        <Field label="Confirm password">
          <div className="relative">
            <Input
              className="h-10 pr-10"
              type="password"
              value={confirm}
              onChange={(e) => {
                setConfirm(e.target.value)
                setMismatch(false)
              }}
              autoComplete="new-password"
              maxLength={256}
              aria-invalid={mismatch}
            />
            {confirm && confirm === password && (
              <Check className="absolute top-1/2 right-3 size-4 -translate-y-1/2 animate-in text-status-good zoom-in-50 fade-in" />
            )}
          </div>
        </Field>
        <FormError error={mismatch ? "Passwords don't match" : signUp.error} />
        <div className="flex gap-3">
          <Button type="button" variant="outline" className="h-10" onClick={() => setStep('profile')}>
            <ArrowLeft /> Back
          </Button>
          <Button type="submit" className={cn(brandButton, 'flex-1')} disabled={signUp.isPending}>
            {signUp.isPending ? 'Creating account…' : 'Create account'}
          </Button>
        </div>
      </form>
    </AuthForm>
  )
}
