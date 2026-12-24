import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, redirect, useLocation, useNavigate } from '@tanstack/react-router'
import { useState, useSyncExternalStore } from 'react'
import { AuthCard } from '@/components/app/auth-card'
import { FormError } from '@/components/app/form'
import { InviteCodeForm } from '@/components/invites/invite-code-form'
import { OrgBadge } from '@/components/invites/received-invites'
import { SignInPrompt } from '@/components/invites/sign-in-prompt'
import { Button } from '@/components/ui/button'
import { rememberOrg } from '@/hooks/use-org'
import { inviteCodePreviewQuery, roleSummary, useRedeemInviteCode } from '@/lib/core'
import { emailVerified, isSignedIn, subscribe } from '@/lib/session'

export const Route = createFileRoute('/join')({
  beforeLoad: ({ location }) => {
    if (isSignedIn() && !emailVerified()) {
      throw redirect({ to: '/verify-email', search: { redirect: `/join${location.hash ? `#${location.hash}` : ''}` } })
    }
  },
  component: Join,
})

// The code travels in the fragment so it stays out of server logs.
function Join() {
  const code = useLocation({ select: (l) => decodeURIComponent(l.hash).trim() })
  const signedIn = useSyncExternalStore(subscribe, isSignedIn)

  if (!signedIn) {
    return (
      <SignInPrompt
        title="Join an organization"
        description="Sign in or create an account to use this invite code."
        back={`/join${code ? `#${code}` : ''}`}
      />
    )
  }
  if (!code) return <EnterCode />
  return <Preview key={code} code={code} />
}

function EnterCode() {
  const navigate = useNavigate()
  const [value, setValue] = useState('')

  return (
    <AuthCard title="Join an organization" description="Enter the invite code a teammate shared with you.">
      <InviteCodeForm
        value={value}
        onChange={setValue}
        onSubmit={(code) => void navigate({ to: '/join', hash: code, replace: true })}
      />
    </AuthCard>
  )
}

function Preview({ code }: { code: string }) {
  const navigate = useNavigate()
  const preview = useQuery(inviteCodePreviewQuery(code))
  const redeem = useRedeemInviteCode()

  if (preview.isPending) return <AuthCard title="Join an organization">{null}</AuthCard>

  if (preview.error) {
    return (
      <AuthCard
        title="Invite code not valid"
        description="It may have been revoked, expired or used up. Check it with whoever shared it."
      >
        <div className="space-y-4">
          <p className="text-center font-mono text-sm tracking-widest text-muted-foreground">{code}</p>
          <Button asChild variant="outline" className="w-full">
            <Link to="/join" replace>
              Try another code
            </Link>
          </Button>
        </div>
      </AuthCard>
    )
  }

  const { org, roles, member } = preview.data
  const open = () => void navigate({ to: '/$org', params: { org: org.slug } })

  return (
    <AuthCard title={member ? `You're already in ${org.name}` : `Join ${org.name}`}>
      <div className="space-y-4">
        <div className="flex items-center gap-3 rounded-lg border bg-panel-raised p-3">
          <OrgBadge org={org} />
          <div className="min-w-0">
            <div className="truncate font-medium">{org.name}</div>
            <div className="truncate text-xs text-muted-foreground">
              {member
                ? 'You are a member'
                : roles.length
                  ? `Joins as ${roleSummary(roles)}`
                  : 'Joins without any roles'}
            </div>
          </div>
        </div>
        <FormError error={redeem.error} />
        {member ? (
          <Button className="w-full" onClick={open}>
            Open {org.name}
          </Button>
        ) : (
          <Button
            className="w-full"
            disabled={redeem.isPending}
            onClick={() =>
              redeem.mutate(code, {
                onSuccess: (joined) => {
                  rememberOrg(joined.id)
                  void navigate({ to: '/$org', params: { org: joined.slug }, replace: true })
                },
              })
            }
          >
            {redeem.isPending ? 'Joining…' : `Join ${org.name}`}
          </Button>
        )}
      </div>
    </AuthCard>
  )
}
