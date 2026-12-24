import { createFileRoute, Link, redirect } from '@tanstack/react-router'
import { useSyncExternalStore } from 'react'
import { AuthCard } from '@/components/app/auth-card'
import { ReceivedInvites } from '@/components/invites/received-invites'
import { SignInPrompt } from '@/components/invites/sign-in-prompt'
import { Button } from '@/components/ui/button'
import { appHome } from '@/lib/redirect'
import { emailVerified, isSignedIn, subscribe } from '@/lib/session'

export const Route = createFileRoute('/invites')({
  beforeLoad: () => {
    if (isSignedIn() && !emailVerified()) throw redirect({ to: '/verify-email', search: { redirect: '/invites' } })
  },
  component: Invites,
})

function Invites() {
  const signedIn = useSyncExternalStore(subscribe, isSignedIn)

  if (!signedIn) {
    return (
      <SignInPrompt
        title="You're invited"
        description="Sign in or create an account with the email address your invite was sent to."
        back="/invites"
      />
    )
  }

  return (
    <AuthCard title="Invites" description="Organizations that invited you to join them on Mapache.">
      <ReceivedInvites
        empty={
          <div className="space-y-4 text-center">
            <p className="text-sm text-muted-foreground">
              You have no pending invites. Invites only show up for the email address they were sent to.
            </p>
            <Button asChild variant="outline" className="w-full">
              <Link to={appHome}>Open Mapache</Link>
            </Button>
          </div>
        }
      />
    </AuthCard>
  )
}
