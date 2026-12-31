import { createFileRoute, Navigate } from '@tanstack/react-router'
import { useOrg } from '@/hooks/use-org'
import { lastDashboard } from '@/lib/dashboards'

export const Route = createFileRoute('/_app/$org/$vehicle/')({
  component: VehicleHome,
})

function VehicleHome() {
  const org = useOrg()
  const params = Route.useParams()
  const dashboard = lastDashboard(org.id)
  return dashboard ? (
    <Navigate to="/$org/$vehicle/dashboards/$dashboard" params={{ ...params, dashboard }} replace />
  ) : (
    <Navigate to="/$org/$vehicle/dashboards" params={params} replace />
  )
}
