import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, redirect, useNavigate } from '@tanstack/react-router'
import { ArrowRight, Mail } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { AuthForm } from '@/components/auth/auth-form'
import { useOnboarding, type Step } from '@/components/auth/onboarding-state'
import { brandButton } from '@/components/auth/styles'
import { InviteCodeForm } from '@/components/invites/invite-code-form'
import { ReceivedInvites } from '@/components/invites/received-invites'
import { Field, FormError } from '@/components/app/form'
import { SlugHint } from '@/components/app/slug-hint'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { rememberOrg } from '@/hooks/use-org'
import { slugify } from '@/lib/format'
import { meQuery, orgsQuery, receivedInvitesQuery, useCreateOrg, useSaveProfile, type User } from '@/lib/core'
import { redirectSearch, safeRedirect } from '@/lib/redirect'
import { SessionExpiredError, emailVerified, isSignedIn } from '@/lib/session'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/_auth/welcome')({
  validateSearch: redirectSearch,
  beforeLoad: ({ location }) => {
    if (!isSignedIn()) throw redirect({ to: '/login', search: { redirect: location.href } })
    if (!emailVerified()) throw redirect({ to: '/verify-email', search: { redirect: location.href } })
  },
  loader: async ({ context: { queryClient }, location }) => {
    try {
      await Promise.all([queryClient.ensureQueryData(meQuery), queryClient.ensureQueryData(orgsQuery)])
    } catch (error) {
      if (error instanceof SessionExpiredError) throw redirect({ to: '/login', search: { redirect: location.href } })
      throw error
    }
  },
  component: Welcome,
})

function Welcome() {
  const search = Route.useSearch()
  const { data: me } = useSuspenseQuery(meQuery)
  const { data: orgs } = useSuspenseQuery(orgsQuery)
  const target = safeRedirect(search.redirect)
  const joiningByInvite = target.startsWith('/invites') || target.startsWith('/join')

  useFillDraft(me)

  if (!me.first_name) return <ProfileStep />
  if (orgs.length === 0 && !joiningByInvite) return <TeamStep />
  return <Finish href={target} />
}

// Someone arriving here after signing in (not straight from sign-up) still sees
// their own details on the entry card.
function useFillDraft(me: User) {
  const { draft, update } = useOnboarding()
  const empty = !draft.email
  useEffect(() => {
    if (empty) update({ firstName: me.first_name ?? '', lastName: me.last_name ?? '', email: me.entity.email })
  }, [empty, me, update])
}

function useStep(step: Step) {
  const { setStep } = useOnboarding()
  useEffect(() => setStep(step), [setStep, step])
}

function Finish({ href }: { href: string }) {
  const navigate = useNavigate()
  useEffect(() => {
    void navigate({ href, replace: true })
  }, [navigate, href])
  return null
}

function ProfileStep() {
  useStep('profile')
  const { draft, update } = useOnboarding()
  const save = useSaveProfile()

  return (
    <AuthForm
      step="profile"
      title="What should we call you?"
      description="Your name is shown to everyone in your organizations."
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          save.mutate({ first_name: draft.firstName.trim(), last_name: draft.lastName.trim() })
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
        <FormError error={save.error} />
        <Button type="submit" className={brandButton} disabled={save.isPending}>
          Continue <ArrowRight />
        </Button>
      </form>
    </AuthForm>
  )
}

function TeamStep() {
  useStep('team')
  const { draft, update } = useOnboarding()
  const pendingInvites = useOpenJoinForInvites()

  return (
    <AuthForm
      step="team"
      title={draft.joining ? 'Join your team' : 'Set up your team'}
      description={
        draft.joining
          ? 'Join a team that already uses Mapache.'
          : "Organizations hold your team's vehicles and data. You can invite everyone else next."
      }
    >
      <div className="space-y-6">
        {!draft.joining && pendingInvites > 0 && (
          <button
            type="button"
            onClick={() => update({ joining: true })}
            className="flex w-full items-center gap-3 rounded-lg border border-hud/40 bg-hud/10 px-3 py-2.5 text-left text-sm transition-colors hover:bg-hud/15"
          >
            <Mail className="size-4 shrink-0 text-hud" />
            <span className="flex-1">
              You have {pendingInvites} {pendingInvites === 1 ? 'invite' : 'invites'} to join{' '}
              {pendingInvites === 1 ? 'a team' : 'teams'}.
            </span>
            <span className="flex items-center gap-1 font-medium text-hud">
              View <ArrowRight className="size-3.5" />
            </span>
          </button>
        )}
        <div className="grid grid-cols-2 gap-1 rounded-lg border bg-muted/40 p-1 text-sm font-medium">
          {[
            { joining: false, label: 'Create a team' },
            { joining: true, label: 'Join a team' },
          ].map((option) => (
            <button
              key={option.label}
              type="button"
              onClick={() => update({ joining: option.joining })}
              className={cn(
                'h-8 rounded-md transition-colors',
                draft.joining === option.joining
                  ? 'bg-background text-foreground shadow-sm'
                  : 'text-muted-foreground hover:text-foreground',
              )}
            >
              {option.label}
            </button>
          ))}
        </div>
        {draft.joining ? <JoinForm /> : <CreateForm />}
      </div>
    </AuthForm>
  )
}

function useOpenJoinForInvites() {
  const { update } = useOnboarding()
  const invites = useQuery(receivedInvitesQuery)
  const opened = useRef(false)
  const pending = invites.data?.length ?? 0
  useEffect(() => {
    if (pending > 0 && !opened.current) {
      opened.current = true
      update({ joining: true })
    }
  }, [pending, update])
  return pending
}

function CreateForm() {
  const { draft, update } = useOnboarding()
  const create = useCreateOrg()
  const [slugEdited, setSlugEdited] = useState(false)

  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        create.mutate(
          { name: draft.orgName.trim(), slug: slugify(draft.orgSlug) },
          { onSuccess: (org) => rememberOrg(org.id) },
        )
      }}
    >
      <Field label="Name">
        <Input
          className="h-10"
          value={draft.orgName}
          onChange={(e) =>
            update({ orgName: e.target.value, ...(!slugEdited && { orgSlug: slugify(e.target.value) }) })
          }
          placeholder="Gaucho Racing"
          autoFocus
          maxLength={100}
        />
      </Field>
      <Field label="URL" hint={<SlugHint value={draft.orgSlug} fallback="Lowercase letters, numbers, and hyphens." />}>
        <Input
          className="h-10 font-mono"
          value={draft.orgSlug}
          onChange={(e) => {
            setSlugEdited(true)
            update({ orgSlug: e.target.value })
          }}
          placeholder="gaucho-racing"
          maxLength={40}
        />
      </Field>
      <FormError error={create.error} />
      <Button type="submit" className={brandButton} disabled={create.isPending}>
        {create.isPending ? 'Creating team…' : 'Create team'}
      </Button>
    </form>
  )
}

function JoinForm() {
  const navigate = useNavigate()
  const [code, setCode] = useState('')

  return (
    <div className="space-y-6">
      <ReceivedInvites />
      <div className="space-y-2">
        <p className="text-sm text-muted-foreground">Have an invite code? Enter it to join that team.</p>
        <InviteCodeForm
          value={code}
          onChange={setCode}
          onSubmit={(value) => void navigate({ to: '/join', hash: value })}
          submitLabel="Use invite code"
          buttonClassName={brandButton}
        />
      </div>
    </div>
  )
}
