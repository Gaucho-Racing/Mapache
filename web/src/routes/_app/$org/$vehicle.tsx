import { Outlet, createFileRoute } from '@tanstack/react-router'
import { ensureVehicle } from '@/hooks/use-vehicle'

export const Route = createFileRoute('/_app/$org/$vehicle')({
  beforeLoad: ({ context: { queryClient }, params }) => ensureVehicle(queryClient, params),
  component: Outlet,
})
