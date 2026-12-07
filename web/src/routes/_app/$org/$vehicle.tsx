import { Outlet, createFileRoute, notFound } from '@tanstack/react-router'
import { findVehicle } from '@/mocks/vehicles'

export const Route = createFileRoute('/_app/$org/$vehicle')({
  beforeLoad: ({ params }) => {
    if (!findVehicle(params.vehicle)) throw notFound()
  },
  component: Outlet,
})
