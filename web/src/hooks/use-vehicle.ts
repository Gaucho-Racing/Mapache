import { useSuspenseQuery, type QueryClient } from '@tanstack/react-query'
import { redirect, useParams } from '@tanstack/react-router'
import { useOrg } from '@/hooks/use-org'
import { vehiclesQuery, type Organization, type Vehicle } from '@/lib/core'
import { telemetryFor } from '@/mocks/telemetry'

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

export function useTelemetry(vehicle: Vehicle) {
  return telemetryFor(vehicle.slug)
}

export function isLive(vehicle: Vehicle) {
  return !vehicle.archived_at && telemetryFor(vehicle.slug)?.live === true
}

// Where /app and /$org land: the org's vehicle dashboard, or the vehicles page
// when there is no active vehicle to show.
export async function landOn(queryClient: QueryClient, org: Organization): Promise<never> {
  const vehicle = pickVehicle(org, await queryClient.ensureQueryData(vehiclesQuery(org.id)))
  if (!vehicle) throw redirect({ to: '/$org/vehicles', params: { org: org.slug } })
  throw redirect({ to: '/$org/$vehicle/dashboard', params: { org: org.slug, vehicle: vehicle.slug } })
}
