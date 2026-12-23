import { useQuery } from '@tanstack/react-query'
import { Link, createFileRoute, redirect, useLocation, useNavigate } from '@tanstack/react-router'
import { useSyncExternalStore } from 'react'
import { AuthCard } from '@/components/app/auth-card'
import { FormError } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import { displayName, meQuery, useAcceptInvite } from '@/lib/core'
import { emailVerified, isSignedIn, subscribe } from '@/lib/session'

export const Route = createFileRoute('/invite')({
  beforeLoad: ({ location }) => {
    if (isSignedIn() && !emailVerified()) {
      throw redirect({
        to: '/verify-email',
        search: { redirect: `/invite${location.hash ? `#${location.hash}` : ''}` },
      })
    }
  },
  component: AcceptInvite,
})

// The token travels in the fragment so it never reaches server logs.
function AcceptInvite() {
  const token = useLocation({ select: (l) => l.hash })
  const signedIn = useSyncExternalStore(subscribe, isSignedIn)
  const back = { redirect: `/invite#${token}` }

  if (!token) {
    return (
      <AuthCard title="Invite link incomplete" description="Open the full link from your invite, or ask for a new one.">
        <Button asChild variant="outline" className="w-full">
          <Link to="/">Back to Mapache</Link>
        </Button>
      </AuthCard>
    )
  }

  if (!signedIn) {
    return (
      <AuthCard
        title="You're invited"
        description="Sign in or create an account to join the organization."
        footer={
          <>
            New to Mapache?{' '}
            <Link to="/register" search={back} className="font-medium text-hud underline-offset-4 hover:underline">
              Create an account
            </Link>
          </>
        }
      >
        <Button asChild className="w-full">
          <Link to="/login" search={back}>
            Sign in to accept
          </Link>
        </Button>
      </AuthCard>
    )
  }

  return <Accept token={token} />
}

function Accept({ token }: { token: string }) {
  const navigate = useNavigate()
  const me = useQuery(meQuery)
  const accept = useAcceptInvite()

  return (
    <AuthCard
      title="Join organization"
      description={
        me.data ? (
          <>
            You're signed in as <span className="font-medium text-foreground">{me.data.entity.email}</span>.
          </>
        ) : undefined
      }
    >
      <div className="space-y-4">
        <p className="text-sm text-muted-foreground">
          Accepting adds {me.data ? displayName(me.data) : 'you'} to the organization with the roles the invite grants.
        </p>
        <FormError error={accept.error} />
        <Button
          className="w-full"
          disabled={accept.isPending}
          onClick={() =>
            accept.mutate(token, {
              onSuccess: (org) => {
                void navigate({ to: '/$org', params: { org: org.slug }, replace: true })
              },
            })
          }
        >
          Accept invite
        </Button>
      </div>
    </AuthCard>
  )
}
