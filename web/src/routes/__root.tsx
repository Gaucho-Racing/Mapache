import { Link, Outlet, createRootRoute } from '@tanstack/react-router'
import { Button } from '@/components/ui/button'

export const Route = createRootRoute({
  component: Outlet,
  notFoundComponent: NotFound,
})

function NotFound() {
  return (
    <main className="flex min-h-svh flex-col items-center justify-center gap-6 px-4 text-center">
      <img src="/mapache.png" alt="" className="h-14 w-auto opacity-80" />
      <div className="space-y-2">
        <h1 className="text-3xl font-semibold">Page not found</h1>
        <p className="text-muted-foreground">Nothing lives at this address.</p>
      </div>
      <Button asChild variant="outline">
        <Link to="/">Back to Mapache</Link>
      </Button>
    </main>
  )
}
