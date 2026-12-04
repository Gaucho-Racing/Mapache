import { Outlet, createFileRoute } from '@tanstack/react-router'
import { Rail } from '@/components/hud/rail'

export const Route = createFileRoute('/_app')({
  component: AppLayout,
})

function AppLayout() {
  return (
    <div className="flex min-h-svh bg-grid">
      <Rail />
      <div className="min-w-0 flex-1">
        <Outlet />
      </div>
    </div>
  )
}
