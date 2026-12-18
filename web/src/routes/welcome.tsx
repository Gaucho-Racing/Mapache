import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, redirect, useNavigate } from '@tanstack/react-router'
import { useEffect, useState } from 'react'
import { AuthCard } from '@/components/app/auth-card'
import { Field, FormError } from '@/components/app/form'
import { slugify } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { rememberOrg } from '@/hooks/use-org'
import { meQuery, orgsQuery, useCreateOrg, useSaveProfile } from '@/lib/core'
import { redirectSearch, safeRedirect } from '@/lib/redirect'
import { SessionExpiredError, isSignedIn } from '@/lib/session'

export const Route = createFileRoute('/welcome')({
  validateSearch: redirectSearch,
  beforeLoad: ({ location }) => {
    if (!isSignedIn()) throw redirect({ to: '/login', search: { redirect: location.href } })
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
  const joiningByInvite = target.startsWith('/invite')

  if (!me.first_name) {
    return <ProfileStep />
  }
  if (orgs.length === 0 && !joiningByInvite) {
    return <OrgStep />
  }
  return <Finish href={target} />
}

function Finish({ href }: { href: string }) {
  const navigate = useNavigate()
  useEffect(() => {
    void navigate({ href, replace: true })
  }, [navigate, href])
  return null
}

function ProfileStep() {
  const save = useSaveProfile()
  return (
    <AuthCard title="What should we call you?" description="Your name is shown to everyone in your organizations.">
      <form
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          const form = new FormData(event.currentTarget)
          save.mutate({ first_name: String(form.get('first_name')), last_name: String(form.get('last_name')) })
        }}
      >
        <div className="grid grid-cols-2 gap-3">
          <Field label="First name">
            <Input name="first_name" autoComplete="given-name" required autoFocus maxLength={100} />
          </Field>
          <Field label="Last name">
            <Input name="last_name" autoComplete="family-name" required maxLength={100} />
          </Field>
        </div>
        <FormError error={save.error} />
        <Button type="submit" className="w-full" disabled={save.isPending}>
          Continue
        </Button>
      </form>
    </AuthCard>
  )
}

function OrgStep() {
  const create = useCreateOrg()
  const [name, setName] = useState('')
  const [slug, setSlug] = useState<string | null>(null)

  return (
    <AuthCard
      title="Create your organization"
      description="Organizations hold your team's vehicles and data. Joining an existing one? Open the invite link you were sent."
    >
      <form
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          create.mutate({ name, slug: slug ?? slugify(name) }, { onSuccess: (org) => rememberOrg(org.id) })
        }}
      >
        <Field label="Name">
          <Input value={name} onChange={(e) => setName(e.target.value)} required autoFocus maxLength={100} />
        </Field>
        <Field label="URL slug" hint="Lowercase letters, numbers and hyphens.">
          <Input
            value={slug ?? slugify(name)}
            onChange={(e) => setSlug(e.target.value)}
            required
            minLength={3}
            maxLength={40}
            className="font-mono"
          />
        </Field>
        <FormError error={create.error} />
        <Button type="submit" className="w-full" disabled={create.isPending}>
          Create organization
        </Button>
      </form>
    </AuthCard>
  )
}
