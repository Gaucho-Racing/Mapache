import { Link } from '@tanstack/react-router'
import { AuthCard } from '@/components/app/auth-card'
import { Button } from '@/components/ui/button'

export function SignInPrompt({ title, description, back }: { title: string; description: string; back: string }) {
  const search = { redirect: back }
  return (
    <AuthCard
      title={title}
      description={description}
      footer={
        <>
          New to Mapache?{' '}
          <Link to="/register" search={search} className="font-medium text-hud underline-offset-4 hover:underline">
            Create an account
          </Link>
        </>
      }
    >
      <Button asChild className="w-full">
        <Link to="/login" search={search}>
          Sign in to continue
        </Link>
      </Button>
    </AuthCard>
  )
}
