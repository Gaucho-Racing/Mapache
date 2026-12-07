import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link, createFileRoute, redirect, useNavigate } from '@tanstack/react-router'
import { AuthSplit } from '@/components/auth/auth-split'
import { brandButton } from '@/components/auth/styles'
import { Field, FormError } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { register } from '@/lib/auth'
import { redirectSearch, safeRedirect } from '@/lib/redirect'
import { isSignedIn } from '@/lib/session'

export const Route = createFileRoute('/register')({
  validateSearch: redirectSearch,
  beforeLoad: ({ search }) => {
    if (isSignedIn()) throw redirect({ href: safeRedirect(search.redirect) })
  },
  component: Register,
})

function Register() {
  const search = Route.useSearch()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const signUp = useMutation({
    mutationFn: ({ email, password }: { email: string; password: string }) => register(email, password),
    onSuccess: () => {
      queryClient.clear()
      return navigate({ to: '/welcome', search, replace: true })
    },
  })

  return (
    <AuthSplit
      title="Create your account"
      description="You'll set up your profile and organization next."
      footer={
        <>
          Already have an account?{' '}
          <Link to="/login" search={search} className="font-medium text-foreground hover:underline">
            Sign in
          </Link>
        </>
      }
    >
      <form
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          const form = new FormData(event.currentTarget)
          signUp.mutate({ email: String(form.get('email')), password: String(form.get('password')) })
        }}
      >
        <Field label="Email">
          <Input
            name="email"
            className="h-10"
            placeholder="you@team.com"
            type="email"
            autoComplete="email"
            required
            autoFocus
          />
        </Field>
        <Field label="Password" hint="At least 8 characters.">
          <Input
            name="password"
            className="h-10"
            type="password"
            autoComplete="new-password"
            required
            minLength={8}
            maxLength={256}
          />
        </Field>
        <FormError error={signUp.error} />
        <Button type="submit" className={brandButton} disabled={signUp.isPending}>
          {signUp.isPending ? 'Creating account…' : 'Create account'}
        </Button>
      </form>
    </AuthSplit>
  )
}
