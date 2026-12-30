import { keepPreviousData, queryOptions } from '@tanstack/react-query'
import type { Severity } from '@/components/dashboard/mock-data'
import { request } from '@/lib/api'

export type Transport = 'http' | 'mqtt' | 'kafka'

export type ProblemKind =
  'invalid_signals' | 'invalid_frames' | 'malformed' | 'too_large' | 'rate_limited' | 'credential' | 'unavailable'

export type ActivityRange = '1h' | '6h' | '24h' | '7d'

export type StreamActivity = {
  vehicle_id: string
  device_id: string
  transport: Transport
  last_at: string | null
  messages: number
  flagged: number
  refused: number
  accepted: number
  rejected: number
  bytes: number
  accepted_series: number[]
  flagged_series: number[]
}

export type Activity = {
  from: string
  to: string
  bucket_seconds: number
  streams: StreamActivity[]
}

export type IngestProblem = {
  at: string
  vehicle_id: string
  device_id: string
  key_id: string
  transport: Transport
  kind: ProblemKind
  message: string
  upload_id: string
  accepted: number
  rejected: number
  errors: { index: number; error: string }[]
}

export type ProblemFilter = { vehicle_id?: string; device_id?: string; transport?: Transport }

export const transports: Record<Transport, { label: string; color: string }> = {
  http: { label: 'HTTP', color: 'var(--series-1)' },
  mqtt: { label: 'MQTT', color: 'var(--series-2)' },
  kafka: { label: 'Kafka', color: 'var(--series-3)' },
}

export const problemKinds: Record<ProblemKind, { label: string; severity: Severity }> = {
  invalid_signals: { label: 'Signals rejected', severity: 'warning' },
  invalid_frames: { label: 'Frames rejected', severity: 'warning' },
  rate_limited: { label: 'Rate limited', severity: 'warning' },
  malformed: { label: 'Unreadable message', severity: 'serious' },
  too_large: { label: 'Too large', severity: 'serious' },
  credential: { label: 'Key refused', severity: 'critical' },
  unavailable: { label: 'Not stored', severity: 'serious' },
}

export const transportOrder: Transport[] = ['http', 'mqtt', 'kafka']

export const activityRanges: { value: ActivityRange; label: string }[] = [
  { value: '1h', label: 'Last hour' },
  { value: '6h', label: 'Last 6 hours' },
  { value: '24h', label: 'Last 24 hours' },
  { value: '7d', label: 'Last 7 days' },
]

const REFRESH_MS = 15_000

export type VehicleSummary = {
  signals: number
  unique_signals: number
  first_reading_at: string | null
  last_reading_at: string | null
  uploads: number
  uploads_week: number
  bytes: number
  bytes_week: number
  devices: number
  last_upload_at: string | null
  last_transport: Transport | ''
}

const base = (orgID: string) => `/ingest/orgs/${encodeURIComponent(orgID)}`

export const ingestKeys = {
  activity: (orgID: string, range: ActivityRange, deviceID: string) =>
    ['ingest', orgID, 'activity', range, deviceID] as const,
  problems: (orgID: string, range: ActivityRange, filter: ProblemFilter) =>
    ['ingest', orgID, 'problems', range, filter] as const,
  vehicleSummary: (orgID: string, vehicleID: string) => ['ingest', orgID, 'vehicle-summary', vehicleID] as const,
}

export const vehicleSummaryQuery = (orgID: string, vehicleID: string) =>
  queryOptions({
    queryKey: ingestKeys.vehicleSummary(orgID, vehicleID),
    queryFn: () => request<VehicleSummary>('GET', `${base(orgID)}/vehicles/${encodeURIComponent(vehicleID)}/summary`),
    refetchInterval: REFRESH_MS,
  })

export const deviceActivityQuery = (orgID: string, deviceID: string, range: ActivityRange) =>
  queryOptions({
    queryKey: ingestKeys.activity(orgID, range, deviceID),
    queryFn: () =>
      request<Activity>('GET', `${base(orgID)}/activity?${new URLSearchParams({ range, device_id: deviceID })}`),
    refetchInterval: REFRESH_MS,
    placeholderData: keepPreviousData,
  })

export const orgActivityQuery = (orgID: string) =>
  queryOptions({
    queryKey: ingestKeys.activity(orgID, '1h', ''),
    queryFn: () => request<Activity>('GET', `${base(orgID)}/activity?${new URLSearchParams({ range: '1h' })}`),
    refetchInterval: REFRESH_MS,
    placeholderData: keepPreviousData,
  })

export function lastUploadAt(
  streams: StreamActivity[],
  match: { deviceID?: string; vehicleID?: string },
): string | null {
  return latestAt(
    streams.filter(
      (s) =>
        (!match.deviceID || s.device_id === match.deviceID) && (!match.vehicleID || s.vehicle_id === match.vehicleID),
    ),
  )
}

export const problemsQuery = (orgID: string, range: ActivityRange, filter: ProblemFilter, limit = 50) =>
  queryOptions({
    queryKey: [...ingestKeys.problems(orgID, range, filter), limit],
    queryFn: () => {
      const params = new URLSearchParams({ range, limit: String(limit) })
      for (const [key, value] of Object.entries(filter)) if (value) params.set(key, value)
      return request<IngestProblem[]>('GET', `${base(orgID)}/problems?${params}`)
    },
    refetchInterval: REFRESH_MS,
    placeholderData: keepPreviousData,
  })

const LIVE_MS = 2 * 60_000

export function latestAt(streams: StreamActivity[]) {
  return streams.reduce<string | null>(
    (latest, s) => (s.last_at && (!latest || s.last_at > latest) ? s.last_at : latest),
    null,
  )
}

export function isLive(lastAt: string | null, now = Date.now()) {
  return lastAt !== null && now - Date.parse(lastAt) < LIVE_MS
}
