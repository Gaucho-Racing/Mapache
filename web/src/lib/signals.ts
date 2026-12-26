import { queryOptions, useMutation, useQueryClient } from '@tanstack/react-query'
import { request } from '@/lib/api'

export type SignalInfo = {
  name: string
  readings: number
  first_at: string
  last_at: string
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

export type MappingInput = { source: string; scale: number; offset: number }

const vehiclePath = (orgId: string, vehicleId: string) =>
  `/signals/orgs/${encodeURIComponent(orgId)}/vehicles/${encodeURIComponent(vehicleId)}`

const keys = {
  signals: (orgId: string, vehicleId: string) => ['signals', orgId, vehicleId, 'signals'] as const,
  universal: (orgId: string, vehicleId: string) => ['signals', orgId, vehicleId, 'universal'] as const,
}

export const vehicleSignalsQuery = (orgId: string, vehicleId: string) =>
  queryOptions({
    queryKey: keys.signals(orgId, vehicleId),
    queryFn: () => request<SignalInfo[]>('GET', `${vehiclePath(orgId, vehicleId)}/signals`),
    staleTime: 60_000,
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
