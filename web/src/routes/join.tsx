import { useQuery } from '@tanstack/react-query'
import { ArrowRight } from 'lucide-react'
import { createFileRoute, Link, redirect, useLocation, useNavigate } from '@tanstack/react-router'
import { useState, useSyncExternalStore } from 'react'
import { AuthCard } from '@/components/app/auth-card'
import { FormError } from '@/components/app/form'
import { brandButton } from '@/components/auth/styles'
import { InviteCodeForm } from '@/components/invites/invite-code-form'
import { OrgBadge } from '@/components/invites/received-invites'
import { SignInPrompt } from '@/components/invites/sign-in-prompt'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { rememberOrg } from '@/hooks/use-org'
import { inviteCodePreviewQuery, meQuery, useRedeemInviteCode } from '@/lib/core'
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
  const me = useQuery(meQuery)
  const redeem = useRedeemInviteCode()

  if (preview.isPending) return <AuthCard title="Checking your invite code…">{null}</AuthCard>

  if (preview.error) {
    return (
      <AuthCard
        title="Invite code not valid"
        description="It may have been revoked, expired, or used up. Check it with whoever shared it."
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
    <AuthCard
      plain
      title={member ? "You're already a member" : "You're invited"}
      description={member ? `You can open ${org.name} any time.` : 'Join this team on Mapache with the roles below.'}
      footer={
        <Link to="/join" replace className="font-medium text-hud underline-offset-4 hover:underline">
          Use a different code
        </Link>
      }
    >
      <div className="overflow-hidden rounded-xl border bg-panel shadow-xs">
        <div className="relative flex flex-col items-center gap-3 px-6 pt-8 pb-6 text-center">
          <div aria-hidden className="absolute inset-x-0 top-0 h-24 bg-linear-to-b from-gr-purple/15 to-transparent" />
          <OrgBadge org={org} className="relative size-16 rounded-2xl text-2xl shadow-lg shadow-gr-pink/20" />
          <div className="relative space-y-1">
            <div className="text-xl font-semibold">{org.name}</div>
            <div className="font-mono text-xs tracking-widest text-muted-foreground">{code.toUpperCase()}</div>
          </div>
        </div>
        <dl className="grid grid-cols-[6rem_1fr] gap-x-3 gap-y-2.5 border-t px-4 py-3 text-sm">
          {!member && (
            <>
              <dt className="text-muted-foreground">Roles</dt>
              <dd className="flex flex-wrap gap-1.5">
                {roles.length ? (
                  roles.map((role) => (
                    <Badge key={role.id} variant="outline" className="text-foreground">
                      {role.name}
                    </Badge>
                  ))
                ) : (
                  <span className="text-muted-foreground">None yet</span>
                )}
              </dd>
            </>
          )}
          <dt className="text-muted-foreground">{member ? 'Signed in as' : 'Joining as'}</dt>
          <dd className="truncate">{me.data?.entity.email}</dd>
        </dl>
        <div className="space-y-3 border-t p-4">
          <FormError error={redeem.error} />
          {member ? (
            <Button className={brandButton} onClick={open}>
              Open {org.name} <ArrowRight />
            </Button>
          ) : (
            <Button
              className={brandButton}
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
              {redeem.isPending ? 'Joining…' : `Join ${org.name}`} <ArrowRight />
            </Button>
          )}
        </div>
      </div>
    </AuthCard>
  )
}
