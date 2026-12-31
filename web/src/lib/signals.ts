import { queryOptions, useMutation, useQueryClient } from '@tanstack/react-query'
import { request } from '@/lib/api'

export type SignalInfo = {
  name: string
  readings: number
  first_at: string
  last_at: string
  last_value: number
  can_schema_id: string
}

export type UniversalSignal = {
  name: string
  label: string
  unit: string
  description: string
  default: string
  source: string
  scale: number
  offset: number
  custom: boolean
  updated_by?: string
  updated_at?: string
}

export const universal = {
  latitude: 'mapache.location.latitude',
  longitude: 'mapache.location.longitude',
  altitude: 'mapache.location.altitude',
  heading: 'mapache.location.heading',
  speed: 'mapache.speed',
} as const

export const universalNames: string[] = Object.values(universal)

export type MappingInput = { source: string; scale: number; offset: number }

export type Series = {
  name: string
  source: { source: string; scale: number; offset: number }
  points: [number, number][]
}

export type SeriesResult = { bucket_ms: number; series: Series[] }

export type SeriesWindow = { names: string[]; from: string; to: string; bucket: string }

const vehiclePath = (orgId: string, vehicleId: string) =>
  `/signals/orgs/${encodeURIComponent(orgId)}/vehicles/${encodeURIComponent(vehicleId)}`

const queryVehiclePath = (orgId: string, vehicleId: string) =>
  `/query/orgs/${encodeURIComponent(orgId)}/vehicles/${encodeURIComponent(vehicleId)}`

const keys = {
  signals: (orgId: string, vehicleId: string) => ['signals', orgId, vehicleId, 'signals'] as const,
  universal: (orgId: string, vehicleId: string) => ['signals', orgId, vehicleId, 'universal'] as const,
}

export const vehicleSignalsQuery = (orgId: string, vehicleId: string) =>
  queryOptions({
    queryKey: keys.signals(orgId, vehicleId),
    queryFn: () => request<SignalInfo[]>('GET', `${queryVehiclePath(orgId, vehicleId)}/signals`),
    staleTime: 60_000,
  })

export const seriesQuery = (orgId: string, vehicleId: string, w: SeriesWindow) =>
  queryOptions({
    queryKey: ['signals', orgId, vehicleId, 'series', w] as const,
    queryFn: () => {
      const params = new URLSearchParams({ names: w.names.join(','), from: w.from, to: w.to, bucket: w.bucket })
      return request<SeriesResult>('GET', `${queryVehiclePath(orgId, vehicleId)}/series?${params}`)
    },
    staleTime: 30_000,
  })

export const universalSignalsQuery = (orgId: string, vehicleId: string) =>
  queryOptions({
    queryKey: keys.universal(orgId, vehicleId),
    queryFn: () => request<UniversalSignal[]>('GET', `${vehiclePath(orgId, vehicleId)}/universal`),
  })

export function useSetMapping(orgId: string, vehicleId: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: ({ name, input }: { name: string; input: MappingInput | null }) =>
      input
        ? request<UniversalSignal>(
            'PUT',
            `${vehiclePath(orgId, vehicleId)}/universal/${encodeURIComponent(name)}`,
            input,
          )
        : request<UniversalSignal>('DELETE', `${vehiclePath(orgId, vehicleId)}/universal/${encodeURIComponent(name)}`),
    onSuccess: (saved) =>
      client.setQueryData<UniversalSignal[]>(keys.universal(orgId, vehicleId), (list) =>
        list?.map((u) => (u.name === saved.name ? saved : u)),
      ),
  })
}
