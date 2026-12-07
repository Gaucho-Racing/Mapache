import { ArrowRight } from 'lucide-react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link, createFileRoute, redirect, useNavigate } from '@tanstack/react-router'
import { AuthForm } from '@/components/auth/auth-form'
import { brandButton, brandLink } from '@/components/auth/styles'
import { Field, FormError } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { login } from '@/lib/auth'
import { redirectSearch, safeRedirect } from '@/lib/redirect'
import { isSignedIn } from '@/lib/session'

export const Route = createFileRoute('/_auth/login')({
  validateSearch: redirectSearch,
  beforeLoad: ({ search }) => {
    if (isSignedIn()) throw redirect({ href: safeRedirect(search.redirect) })
  },
  component: Login,
})

function Login() {
  const search = Route.useSearch()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const signIn = useMutation({
    mutationFn: ({ email, password }: { email: string; password: string }) => login(email, password),
    onSuccess: () => {
      queryClient.clear()
      return navigate({ href: safeRedirect(search.redirect), replace: true })
    },
  })

  return (
    <AuthForm
      title="Welcome back"
      description="Sign in to get back on track."
      footer={
        <>
          New here?{' '}
          <Link to="/register" search={search} className={brandLink}>
            Create an account
          </Link>
        </>
      }
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          const form = new FormData(event.currentTarget)
          signIn.mutate({ email: String(form.get('email')), password: String(form.get('password')) })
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
        <Field label="Password">
          <Input name="password" className="h-10" type="password" autoComplete="current-password" required />
        </Field>
        <FormError error={signIn.error} />
        <Button type="submit" className={brandButton} disabled={signIn.isPending}>
          {signIn.isPending ? (
            'Signing in…'
          ) : (
            <>
              Sign in <ArrowRight />
            </>
          )}
        </Button>
      </form>
    </AuthForm>
  )
}
