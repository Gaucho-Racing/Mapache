import { infiniteQueryOptions, queryOptions, useMutation, useQueryClient } from '@tanstack/react-query'
import { request } from '@/lib/api'

export type VehicleSession = {
  id: string
  org_id: string
  vehicle_id: string
  name: string
  origin: 'inferred' | 'manual'
  started_at: string
  ended_at: string
  distance_m: number | null
  max_speed: number | null
  created_by: string | null
  edited_at: string | null
  edited_by: string | null
  dismissed_at: string | null
  dismissed_by: string | null
  locked: boolean
}

export type SessionSettings = {
  gap_seconds: number | null
  stationary_seconds: number | null
  stationary_meters: number
  jump_meters: number | null
  min_seconds: number
  updated_by?: string
  updated_at?: string
}

export type SessionInput = { name?: string; started_at?: string; ended_at?: string }

const pageSize = 100

const orgPath = (orgId: string) => `/sessions/orgs/${encodeURIComponent(orgId)}`
const vehiclePath = (orgId: string, vehicleId: string) => `${orgPath(orgId)}/vehicles/${encodeURIComponent(vehicleId)}`
const sessionPath = (orgId: string, sessionId: string) => `${orgPath(orgId)}/sessions/${encodeURIComponent(sessionId)}`

const keys = {
  vehicle: (orgId: string, vehicleId: string) => ['sessions', orgId, vehicleId] as const,
  list: (orgId: string, vehicleId: string, dismissed: boolean) =>
    ['sessions', orgId, vehicleId, 'list', dismissed] as const,
  settings: (orgId: string, vehicleId: string) => ['sessions', orgId, vehicleId, 'settings'] as const,
  session: (orgId: string, vehicleId: string, id: string) => ['sessions', orgId, vehicleId, 'session', id] as const,
}

export type SessionNeighbors = { previous: VehicleSession | null; next: VehicleSession | null }

export const sessionsQuery = (orgId: string, vehicleId: string, dismissed = false) =>
  infiniteQueryOptions({
    queryKey: keys.list(orgId, vehicleId, dismissed),
    queryFn: ({ pageParam }) => {
      const params = new URLSearchParams({ limit: String(pageSize) })
      if (pageParam) params.set('before', pageParam)
      if (dismissed) params.set('dismissed', 'true')
      return request<VehicleSession[]>('GET', `${vehiclePath(orgId, vehicleId)}/sessions?${params}`)
    },
    initialPageParam: '',
    getNextPageParam: (last: VehicleSession[]) =>
      last.length === pageSize ? last[last.length - 1].started_at : undefined,
    refetchInterval: 15_000,
  })

export const sessionQuery = (orgId: string, vehicleId: string, id: string) =>
  queryOptions({
    queryKey: keys.session(orgId, vehicleId, id),
    queryFn: () => request<VehicleSession>('GET', sessionPath(orgId, id)),
    retry: false,
  })

export const sessionNeighborsQuery = (orgId: string, vehicleId: string, id: string) =>
  queryOptions({
    queryKey: [...keys.session(orgId, vehicleId, id), 'neighbors'] as const,
    queryFn: () => request<SessionNeighbors>('GET', `${sessionPath(orgId, id)}/neighbors`),
  })

export const sessionSettingsQuery = (orgId: string, vehicleId: string) =>
  queryOptions({
    queryKey: keys.settings(orgId, vehicleId),
    queryFn: () => request<SessionSettings>('GET', `${vehiclePath(orgId, vehicleId)}/settings`),
  })

function useInvalidate(orgId: string, vehicleId: string) {
  const client = useQueryClient()
  return () => client.invalidateQueries({ queryKey: keys.vehicle(orgId, vehicleId) })
}

export function useCreateSession(orgId: string, vehicleId: string) {
  const invalidate = useInvalidate(orgId, vehicleId)
  return useMutation({
    mutationFn: (input: SessionInput) =>
      request<VehicleSession>('POST', `${vehiclePath(orgId, vehicleId)}/sessions`, input),
    onSuccess: invalidate,
  })
}

export function useUpdateSession(orgId: string, vehicleId: string) {
  const invalidate = useInvalidate(orgId, vehicleId)
  return useMutation({
    mutationFn: ({ id, ...input }: SessionInput & { id: string }) =>
      request<VehicleSession>('PATCH', sessionPath(orgId, id), input),
    onSuccess: invalidate,
  })
}

export function useSplitSession(orgId: string, vehicleId: string) {
  const invalidate = useInvalidate(orgId, vehicleId)
  return useMutation({
    mutationFn: ({ id, at }: { id: string; at: string }) =>
      request<VehicleSession[]>('POST', `${sessionPath(orgId, id)}/split`, { at }),
    onSuccess: invalidate,
  })
}

export function useMergeSessions(orgId: string, vehicleId: string) {
  const invalidate = useInvalidate(orgId, vehicleId)
  return useMutation({
    mutationFn: ({ id, other }: { id: string; other: string }) =>
      request<VehicleSession>('POST', `${sessionPath(orgId, id)}/merge`, { session_id: other }),
    onSuccess: invalidate,
  })
}

export function useDismissSession(orgId: string, vehicleId: string) {
  const invalidate = useInvalidate(orgId, vehicleId)
  return useMutation({
    mutationFn: (id: string) => request<void>('POST', `${sessionPath(orgId, id)}/dismiss`),
    onSuccess: invalidate,
  })
}

export function useResetSession(orgId: string, vehicleId: string) {
  const invalidate = useInvalidate(orgId, vehicleId)
  return useMutation({
    mutationFn: (id: string) => request<VehicleSession>('POST', `${sessionPath(orgId, id)}/reset`),
    onSuccess: invalidate,
  })
}

export function useSaveSessionSettings(orgId: string, vehicleId: string) {
  const invalidate = useInvalidate(orgId, vehicleId)
  return useMutation({
    mutationFn: (input: Omit<SessionSettings, 'updated_by' | 'updated_at'>) =>
      request<SessionSettings>('PUT', `${vehiclePath(orgId, vehicleId)}/settings`, input),
    onSuccess: invalidate,
  })
}

const dayFormat = new Intl.DateTimeFormat(undefined, { weekday: 'short', month: 'short', day: 'numeric' })
const timeFormat = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' })

export function sessionTitle(s: Pick<VehicleSession, 'name' | 'started_at'>) {
  return s.name || `Session on ${dayFormat.format(new Date(s.started_at))}`
}

export function sessionTimes(s: Pick<VehicleSession, 'started_at' | 'ended_at'>) {
  return `${timeFormat.format(new Date(s.started_at))} – ${timeFormat.format(new Date(s.ended_at))}`
}

export function sessionSeconds(s: Pick<VehicleSession, 'started_at' | 'ended_at'>) {
  return (Date.parse(s.ended_at) - Date.parse(s.started_at)) / 1000
}

// toLocalInput and fromLocalInput convert between ISO times and the value of a
// datetime-local input, which has no zone and reads as the browser's.
export function toLocalInput(iso: string) {
  const d = new Date(iso)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

export function fromLocalInput(value: string) {
  return new Date(value).toISOString()
}

export function startOfDay(ms: number) {
  const d = new Date(ms)
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()
}

// runsOf joins the buckets that have data into spans of time.
export function runsOf(x: number[], present: boolean[], bucketMs: number) {
  const runs: [number, number][] = []
  present.forEach((p, i) => {
    if (!p) return
    const run = runs.at(-1)
    if (run && run[1] === x[i]) run[1] = x[i] + bucketMs
    else runs.push([x[i], x[i] + bucketMs])
  })
  return runs
}
