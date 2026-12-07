import { createFileRoute, redirect } from '@tanstack/react-router'
import { defaultVehicle } from '@/mocks/vehicles'

export const Route = createFileRoute('/_app/$org/')({
  beforeLoad: ({ params }) => {
    throw redirect({ to: '/$org/$vehicle/dashboard', params: { ...params, vehicle: defaultVehicle.id } })
  },
})
