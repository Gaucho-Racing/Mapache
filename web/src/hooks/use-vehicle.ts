import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { notFound, redirect, useParams } from '@tanstack/react-router'
import { useOrg } from '@/hooks/use-org'
import { orgsQuery, vehiclesQuery, type Organization, type Vehicle } from '@/lib/core'

export function useVehicles() {
  const org = useOrg()
  return useSuspenseQuery(vehiclesQuery(org.id)).data
}

// The default when it is set and active, otherwise the newest active vehicle.
export function pickVehicle(org: Organization, vehicles: Vehicle[]) {
  const active = vehicles.filter((v) => !v.archived_at)
  return active.find((v) => v.id === org.default_vehicle_id) ?? active[0]
}

// The vehicle in the URL, or the org's pick on org pages. Undefined only when
// the org has no active vehicles and no vehicle is in the URL.
export function useVehicle(): Vehicle | undefined {
  const org = useOrg()
  const vehicles = useVehicles()
  const { vehicle: slug } = useParams({ strict: false })
  return vehicles.find((v) => v.slug === slug) ?? pickVehicle(org, vehicles)
}

// For pages under /$org/$vehicle, whose route already rejected unknown slugs.
export function useCurrentVehicle(): Vehicle {
  const vehicle = useVehicle()
  if (!vehicle) throw new Error('useCurrentVehicle used outside a vehicle route')
  return vehicle
}

// Where /app and /$org land: the org's vehicle dashboard, or the vehicles page
// when there is no active vehicle to show.
export async function landOn(queryClient: QueryClient, org: Organization): Promise<never> {
  const vehicle = pickVehicle(org, await queryClient.ensureQueryData(vehiclesQuery(org.id)))
  if (!vehicle) throw redirect({ to: '/$org/vehicles', params: { org: org.slug } })
  throw redirect({ to: '/$org/$vehicle/dashboard', params: { org: org.slug, vehicle: vehicle.slug } })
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
