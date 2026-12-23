import { useMutation, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, redirect, useNavigate } from '@tanstack/react-router'
import { ArrowRight } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { AuthForm } from '@/components/auth/auth-form'
import { useOnboarding } from '@/components/auth/onboarding-state'
import { brandButton, brandLink } from '@/components/auth/styles'
import { Field, FormError } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ApiError } from '@/lib/api'
import { confirmEmailVerification, logout, sendEmailVerification } from '@/lib/auth'
import { useSaveProfile } from '@/lib/core'
import { redirectSearch, safeRedirect } from '@/lib/redirect'
import { SessionExpiredError, accessToken, emailVerified, isSignedIn } from '@/lib/session'

const CODE_LENGTH = 6

export const Route = createFileRoute('/_auth/verify-email')({
  validateSearch: redirectSearch,
  beforeLoad: async ({ search, location }) => {
    if (!isSignedIn()) throw redirect({ to: '/login', search: { redirect: location.href } })
    // The stored token may predate a verification made in another tab or device.
    try {
      await accessToken({ forceRefresh: true })
    } catch (error) {
      if (error instanceof SessionExpiredError) throw redirect({ to: '/login', search: { redirect: location.href } })
      throw error
    }
    if (emailVerified()) throw redirect({ href: safeRedirect(search.redirect) })
  },
  component: VerifyEmail,
})

function VerifyEmail() {
  const search = Route.useSearch()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { draft, setStep } = useOnboarding()
  const saveProfile = useSaveProfile()
  const signingUp = Boolean(draft.firstName.trim() && draft.lastName.trim())
  const [code, setCode] = useState('')
  const [sentTo, setSentTo] = useState<string | null>(null)
  const [resendAt, setResendAt] = useState(0)
  const waitSeconds = useSecondsUntil(resendAt)

  useEffect(() => {
    if (signingUp) setStep('verify')
  }, [signingUp, setStep])

  const send = useMutation({
    mutationFn: sendEmailVerification,
    onSuccess: (sent) => {
      setSentTo(sent.email)
      setResendAt(Date.parse(sent.resend_after))
    },
    onError: (error) => {
      if (error instanceof ApiError && error.retryAfterSeconds !== null) {
        setResendAt(Date.now() + error.retryAfterSeconds * 1000)
      }
    },
  })

  const finish = async () => {
    queryClient.clear()
    if (!signingUp) return navigate({ href: safeRedirect(search.redirect), replace: true })
    // A failed save is picked up again by the profile check on /welcome.
    await saveProfile
      .mutateAsync({ first_name: draft.firstName.trim(), last_name: draft.lastName.trim() })
      .catch(() => {})
    return navigate({ to: '/welcome', search, replace: true })
  }

  const confirm = useMutation({
    mutationFn: confirmEmailVerification,
    onSuccess: finish,
    onError: () => setCode(''),
  })

  const sentOnce = useRef(false)
  useEffect(() => {
    if (sentOnce.current) return
    sentOnce.current = true
    send.mutate()
  }, [send])

  const submit = (value: string) => {
    if (value.length === CODE_LENGTH && !confirm.isPending) confirm.mutate(value)
  }

  // A throttled first send still leaves the last code valid, so only show
  // the send error when it is not just the throttle.
  const sendError = send.error instanceof ApiError && send.error.retryAfterSeconds !== null ? null : send.error

  return (
    <AuthForm
      step={signingUp ? 'verify' : undefined}
      title="Check your email"
      description={
        sentTo ? (
          <>
            We sent a {CODE_LENGTH}-digit code to <span className="font-medium text-foreground">{sentTo}</span>. It
            expires in 10 minutes.
          </>
        ) : (
          `Enter the ${CODE_LENGTH}-digit code we email you to confirm your address.`
        )
      }
      footer={
        <>
          Wrong account?{' '}
          <button
            type="button"
            className={brandLink}
            onClick={async () => {
              await logout()
              queryClient.clear()
              await navigate({ to: '/login', search, replace: true })
            }}
          >
            Sign out
          </button>
        </>
      }
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          submit(code)
        }}
      >
        <Field label="Verification code">
          <Input
            className="h-12 text-center font-mono text-2xl tracking-[0.5em] tabular-nums"
            value={code}
            onChange={(event) => {
              const value = event.target.value.replace(/\D/g, '').slice(0, CODE_LENGTH)
              setCode(value)
              submit(value)
            }}
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={CODE_LENGTH}
            autoFocus
            aria-label="Verification code"
          />
        </Field>
        <FormError error={confirm.error ?? sendError} />
        <Button type="submit" className={brandButton} disabled={code.length !== CODE_LENGTH || confirm.isPending}>
          {confirm.isPending ? (
            'Verifying…'
          ) : (
            <>
              Verify email <ArrowRight />
            </>
          )}
        </Button>
        <p className="text-center text-sm text-muted-foreground">
          Didn't get it?{' '}
          {waitSeconds > 0 ? (
            <span className="tabular-nums">Resend in {waitSeconds}s</span>
          ) : (
            <button type="button" className={brandLink} disabled={send.isPending} onClick={() => send.mutate()}>
              {send.isPending ? 'Sending…' : 'Resend code'}
            </button>
          )}
        </p>
      </form>
    </AuthForm>
  )
}

function useSecondsUntil(deadline: number) {
  const [now, setNow] = useState(0)
  useEffect(() => {
    const tick = () => setNow(Date.now())
    const first = window.setTimeout(tick, 0)
    const timer = window.setInterval(tick, 1000)
    return () => {
      window.clearTimeout(first)
      window.clearInterval(timer)
    }
  }, [deadline])
  return now === 0 ? 0 : Math.max(0, Math.ceil((deadline - now) / 1000))
}
