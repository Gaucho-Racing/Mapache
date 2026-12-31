import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { notFound, redirect, useParams } from '@tanstack/react-router'
import { useOrg } from '@/hooks/use-org'
import { orgsQuery, vehiclesQuery, type Organization, type Vehicle } from '@/lib/core'
import { lastDashboard } from '@/lib/dashboards'

export function useVehicles() {
  const org = useOrg()
  return useSuspenseQuery(vehiclesQuery(org.id)).data
}

// Core lists vehicles newest first, with archived ones last.
function newestActive(vehicles: Vehicle[]) {
  return vehicles.find((v) => !v.archived_at)
}

// The vehicle in the URL, or the newest active one on org pages. Undefined only when
// the org has no active vehicles and no vehicle is in the URL.
export function useVehicle(): Vehicle | undefined {
  const vehicles = useVehicles()
  const { vehicle: slug } = useParams({ strict: false })
  return vehicles.find((v) => v.slug === slug) ?? newestActive(vehicles)
}

// For pages under /$org/$vehicle, whose route already rejected unknown slugs.
export function useCurrentVehicle(): Vehicle {
  const vehicle = useVehicle()
  if (!vehicle) throw new Error('useCurrentVehicle used outside a vehicle route')
  return vehicle
}

// Where /app and /$org land: the newest active vehicle on the dashboard last
// opened in the org, or the vehicles page when there is no active vehicle.
export async function landOn(queryClient: QueryClient, org: Organization): Promise<never> {
  const vehicle = newestActive(await queryClient.ensureQueryData(vehiclesQuery(org.id)))
  if (!vehicle) throw redirect({ to: '/$org/vehicles', params: { org: org.slug } })
  const dashboard = lastDashboard(org.id)
  const params = { org: org.slug, vehicle: vehicle.slug }
  if (dashboard) throw redirect({ to: '/$org/$vehicle/dashboards/$dashboard', params: { ...params, dashboard } })
  throw redirect({ to: '/$org/$vehicle/dashboards', params })
}

// Route guard for any route with a $vehicle param: 404 unless the org has a vehicle with that slug.
export async function ensureVehicle(queryClient: QueryClient, params: { org: string; vehicle: string }) {
  const org = (await queryClient.ensureQueryData(orgsQuery)).find((o) => o.slug === params.org)
  if (!org) throw notFound()
  const find = (vehicles: Vehicle[]) => vehicles.find((v) => v.slug === params.vehicle)
  // A cached list can predate creating or renaming a vehicle, so check the server before giving up.
  const vehicle =
    find(await queryClient.ensureQueryData(vehiclesQuery(org.id))) ??
    find(await queryClient.fetchQuery(vehiclesQuery(org.id)))
  if (!vehicle) throw notFound()
}
