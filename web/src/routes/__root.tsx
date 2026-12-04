import { Link, Outlet, createRootRoute } from '@tanstack/react-router'
import { ArrowLeft } from 'lucide-react'
import { Button } from '@/components/ui/button'

export const Route = createRootRoute({
  component: Outlet,
  notFoundComponent: NotFound,
})

function NotFound() {
  return (
    <main className="flex min-h-svh items-center justify-center bg-grid px-4">
      <div className="hud-corners w-full max-w-md space-y-6 border bg-panel p-8">
        <p className="flex items-center gap-2 label-mono">
          <span className="size-1.5 bg-status-critical" />
          Error 404 · no signal
        </p>
        <h1 className="font-display text-5xl font-bold tracking-tight uppercase">Off track</h1>
        <p className="text-muted-foreground">Nothing lives at this address.</p>
        <Button asChild variant="outline" className="font-mono text-xs tracking-widest uppercase">
          <Link to="/">
            <ArrowLeft /> Back to Mapache
          </Link>
        </Button>
      </div>
    </main>
  )
}
