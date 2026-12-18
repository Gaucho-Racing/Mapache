import type { QueryClient } from '@tanstack/react-query'
import { Link, Outlet, createRootRouteWithContext } from '@tanstack/react-router'
import { ArrowLeft } from 'lucide-react'
import { Button } from '@/components/ui/button'

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  component: Outlet,
  notFoundComponent: NotFound,
})

function NotFound() {
  return (
    <main className="flex min-h-svh items-center justify-center px-4">
      <div className="w-full max-w-md space-y-6 rounded-2xl border bg-panel p-8 shadow-xs">
        <p className="flex items-center gap-2 font-mono text-xs text-muted-foreground">
          <span className="size-1.5 rounded-full bg-status-critical" />
          404 · no signal
        </p>
        <h1 className="text-4xl font-semibold tracking-tight">Off track</h1>
        <p className="text-muted-foreground">Nothing lives at this address.</p>
        <Button asChild variant="outline">
          <Link to="/">
            <ArrowLeft /> Back to Mapache
          </Link>
        </Button>
      </div>
    </main>
  )
}
