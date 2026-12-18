import { Outlet, createFileRoute, notFound } from '@tanstack/react-router'
import { orgsQuery, vehiclesQuery, type Vehicle } from '@/lib/core'

export const Route = createFileRoute('/_app/$org/$vehicle')({
  beforeLoad: async ({ context: { queryClient }, params }) => {
    const org = (await queryClient.ensureQueryData(orgsQuery)).find((o) => o.slug === params.org)
    if (!org) throw notFound()
    const find = (vehicles: Vehicle[]) => vehicles.find((v) => v.slug === params.vehicle)
    // A cached list can predate creating or renaming a vehicle, so check the server before giving up.
    const vehicle =
      find(await queryClient.ensureQueryData(vehiclesQuery(org.id))) ??
      find(await queryClient.fetchQuery(vehiclesQuery(org.id)))
    if (!vehicle) throw notFound()
  },
  component: Outlet,
})
