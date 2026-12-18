import { Link, Outlet, createFileRoute, useLocation } from '@tanstack/react-router'
import { ThemeToggle } from '@/components/app/theme-toggle'
import { AuthPanel } from '@/components/auth/auth-panel'
import { OnboardingProvider } from '@/components/auth/onboarding'

export const Route = createFileRoute('/_auth')({
  component: AuthLayout,
})

function AuthLayout() {
  const signingIn = useLocation({ select: (l) => l.pathname === '/login' })
  return (
    <OnboardingProvider>
      <div className="grid min-h-svh lg:grid-cols-[1.15fr_1fr]">
        <div className="relative hidden border-r lg:block">
          <Link to="/" className="absolute top-8 left-8 z-10 flex items-center gap-2.5">
            <img src="/mapache.png" alt="" className="h-7 w-auto" />
            <span className="font-display text-[28px] leading-none font-bold">Mapache</span>
          </Link>
          <div className="sticky top-0 h-svh">
            <AuthPanel mode={signingIn ? 'telemetry' : 'entry'} />
          </div>
        </div>
        <div className="flex flex-col">
          <header className="flex h-16 items-center justify-between px-6 lg:justify-end">
            <Link to="/" className="flex items-center gap-2.5 lg:hidden">
              <img src="/mapache.png" alt="" className="h-7 w-auto" />
              <span className="font-display text-[28px] leading-none font-bold">Mapache</span>
            </Link>
            <ThemeToggle />
          </header>
          <main className="flex flex-1 items-center justify-center px-6 pt-8 pb-20">
            <Outlet />
          </main>
        </div>
      </div>
    </OnboardingProvider>
  )
}
