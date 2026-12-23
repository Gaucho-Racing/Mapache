import { Outlet, createFileRoute, redirect, useRouter } from '@tanstack/react-router'
import { useEffect } from 'react'
import { AppSidebar } from '@/components/app/app-sidebar'
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar'
import { useOrgs } from '@/hooks/use-org'
import { meQuery, orgsQuery } from '@/lib/core'
import { SessionExpiredError, emailVerified, isSignedIn, subscribe } from '@/lib/session'

export const Route = createFileRoute('/_app')({
  beforeLoad: async ({ context: { queryClient }, location }) => {
    const back = { redirect: location.href }
    if (!isSignedIn()) throw redirect({ to: '/login', search: back })
    if (!emailVerified()) throw redirect({ to: '/verify-email', search: back })
    try {
      const [me, orgs] = await Promise.all([
        queryClient.ensureQueryData(meQuery),
        queryClient.ensureQueryData(orgsQuery),
      ])
      if (!me.first_name || orgs.length === 0) throw redirect({ to: '/welcome', search: back })
    } catch (error) {
      if (error instanceof SessionExpiredError) throw redirect({ to: '/login', search: back })
      throw error
    }
  },
  component: AppLayout,
})

function AppLayout() {
  const router = useRouter()
  const orgs = useOrgs()

  // Rerunning the guard sends people to /login or /welcome when the session
  // ends (another tab, expiry) or they leave their last organization.
  useEffect(
    () =>
      subscribe(() => {
        if (!isSignedIn()) void router.invalidate()
      }),
    [router],
  )
  useEffect(() => {
    if (orgs.length === 0) void router.invalidate()
  }, [orgs.length, router])

  if (orgs.length === 0) return null

  return (
    <SidebarProvider>
      <AppSidebar />
      <SidebarInset className="min-w-0 bg-background">
        <Outlet />
      </SidebarInset>
    </SidebarProvider>
  )
}
