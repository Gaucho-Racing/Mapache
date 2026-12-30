import { queryOptions, useMutation, useQueryClient } from '@tanstack/react-query'
import { ApiError, request } from '@/lib/api'
import { keys as coreKeys } from '@/lib/core'

export type ByteOrder = 'little_endian' | 'big_endian'

export type ValueDescription = { value: number; description: string }
export type Attribute = { name: string; value: string }
export type Diagnostic = { line: number; message: string }

export type DBCSignal = {
  name: string
  start_bit: number
  size: number
  byte_order: ByteOrder
  signed: boolean
  value_type: 'integer' | 'float' | 'double'
  factor: number
  offset: number
  min: number
  max: number
  unit: string
  receivers: string[] | null
  multiplexer: boolean
  multiplex_value: number | null
  multiplex_ranges: { switch: string; low: number; high: number }[] | null
  comment: string
  value_descriptions: ValueDescription[] | null
  attributes: Attribute[] | null
  start_value: number | null
  decodable: boolean
}

export type DBCMessage = {
  id: number
  extended: boolean
  name: string
  size: number
  transmitter: string
  transmitters: string[] | null
  comment: string
  signals: DBCSignal[] | null
  signal_groups: { name: string; repetitions: number; signals: string[] }[] | null
  attributes: Attribute[] | null
  cycle_time_ms: number | null
  fd: boolean
}

export type DBCNode = { name: string; comment: string; attributes: Attribute[] | null }

export type DBCDefinition = {
  version: string
  bit_timing: { baudrate: number; btr1: number; btr2: number } | null
  comment: string
  nodes: DBCNode[] | null
  value_tables: { name: string; values: ValueDescription[] }[] | null
  messages: DBCMessage[] | null
  environment_variables: { name: string; type: string; unit: string; comment: string }[] | null
  attribute_definitions:
    | {
        name: string
        object: string
        kind: string
        min: number | null
        max: number | null
        values: string[] | null
        default: string | null
      }[]
    | null
  attributes: Attribute[] | null
  warnings: Diagnostic[] | null
}

export type CANVersion = {
  id: string
  org_id: string
  database_id: string
  number: number
  note: string
  filename: string
  node_count: number
  message_count: number
  signal_count: number
  warning_count: number
  created_by: string | null
  created_at: string
}

export type CANDatabase = {
  id: string
  org_id: string
  name: string
  description: string
  created_by: string | null
  updated_by: string | null
  created_at: string
  updated_at: string
  latest_version: CANVersion | null
  version_count: number
  vehicle_ids: string[]
}

export type CANDatabaseDetail = CANDatabase & { versions: CANVersion[] }

export type CANVersionDetail = CANVersion & {
  database: CANDatabase
  definition: DBCDefinition
  vehicle_ids: string[]
}

export type CANAssignment = {
  id: string
  org_id: string
  vehicle_id: string
  version_id: string
  effective_from: string
  state: 'current' | 'scheduled' | 'past'
  created_by: string | null
  created_at: string
  version: CANVersion
  database: CANDatabase
}

export type CANDatabaseInput = { name?: string; description?: string }

const base = (orgID: string) => `/core/orgs/${encodeURIComponent(orgID)}/can-databases`
const assignmentsPath = (orgID: string, vehicleID: string) =>
  `/core/orgs/${encodeURIComponent(orgID)}/vehicles/${vehicleID}/can-databases`

export const canKeys = {
  databases: (orgID: string) => [...coreKeys.org(orgID), 'can-databases'] as const,
  database: (orgID: string, id: string) => [...canKeys.databases(orgID), id] as const,
  version: (orgID: string, databaseID: string, id: string) =>
    [...canKeys.database(orgID, databaseID), 'versions', id] as const,
  assignments: (orgID: string, vehicleID: string) =>
    [...coreKeys.org(orgID), 'vehicles', vehicleID, 'can-databases'] as const,
}

export const canDatabasesQuery = (orgID: string) =>
  queryOptions({ queryKey: canKeys.databases(orgID), queryFn: () => request<CANDatabase[]>('GET', base(orgID)) })

export const canDatabaseQuery = (orgID: string, id: string) =>
  queryOptions({
    queryKey: canKeys.database(orgID, id),
    queryFn: () => request<CANDatabaseDetail>('GET', `${base(orgID)}/${id}`),
  })

export const canVersionQuery = (orgID: string, databaseID: string, id: string) =>
  queryOptions({
    queryKey: canKeys.version(orgID, databaseID, id),
    queryFn: () => request<CANVersionDetail>('GET', `${base(orgID)}/${databaseID}/versions/${id}`),
    staleTime: Infinity,
  })

export const canAssignmentsQuery = (orgID: string, vehicleID: string) =>
  queryOptions({
    queryKey: canKeys.assignments(orgID, vehicleID),
    queryFn: () => request<CANAssignment[]>('GET', assignmentsPath(orgID, vehicleID)),
  })

function useCANMutation<TInput, TResult>(orgID: string, fn: (input: TInput) => Promise<TResult>) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSettled: () => client.invalidateQueries({ queryKey: coreKeys.org(orgID) }),
  })
}

export function useCreateCANDatabase(orgID: string) {
  return useCANMutation(orgID, (input: CANDatabaseInput) => request<CANDatabaseDetail>('POST', base(orgID), input))
}

export function useUpdateCANDatabase(orgID: string) {
  return useCANMutation(orgID, ({ id, ...input }: CANDatabaseInput & { id: string }) =>
    request<CANDatabaseDetail>('PATCH', `${base(orgID)}/${id}`, input),
  )
}

export function useDeleteCANDatabase(orgID: string) {
  return useCANMutation(orgID, (id: string) => request<void>('DELETE', `${base(orgID)}/${id}`))
}

export function useUploadCANVersion(orgID: string) {
  return useCANMutation(orgID, ({ databaseID, file, note }: { databaseID: string; file: File; note: string }) => {
    const query = new URLSearchParams({ filename: file.name, note })
    const body = new Blob([file], { type: 'application/octet-stream' })
    return request<CANVersionDetail>('POST', `${base(orgID)}/${databaseID}/versions?${query}`, body)
  })
}

export function useDeleteCANVersion(orgID: string) {
  return useCANMutation(orgID, ({ databaseID, id }: { databaseID: string; id: string }) =>
    request<void>('DELETE', `${base(orgID)}/${databaseID}/versions/${id}`),
  )
}

export function useAssignCANVersion(orgID: string) {
  return useCANMutation(
    orgID,
    ({ vehicleID, versionID, effectiveFrom }: { vehicleID: string; versionID: string; effectiveFrom?: string }) =>
      request<CANAssignment[]>('POST', assignmentsPath(orgID, vehicleID), {
        version_id: versionID,
        effective_from: effectiveFrom,
      }),
  )
}

export function useRemoveCANAssignment(orgID: string) {
  return useCANMutation(orgID, ({ vehicleID, id }: { vehicleID: string; id: string }) =>
    request<CANAssignment[]>('DELETE', `${assignmentsPath(orgID, vehicleID)}/${id}`),
  )
}

export async function downloadCANVersion(orgID: string, databaseID: string, versionID: string) {
  const file = await request<{ filename: string; content: string }>(
    'GET',
    `${base(orgID)}/${databaseID}/versions/${versionID}/file`,
  )
  const bytes = Uint8Array.from(atob(file.content), (c) => c.charCodeAt(0))
  const url = URL.createObjectURL(new Blob([bytes], { type: 'application/octet-stream' }))
  const link = document.createElement('a')
  link.href = url
  link.download = file.filename
  link.click()
  URL.revokeObjectURL(url)
}

export function dbcProblems(error: unknown): Diagnostic[] {
  if (!(error instanceof ApiError) || !error.body || typeof error.body !== 'object') return []
  const problems = (error.body as { problems?: unknown }).problems
  return Array.isArray(problems) ? (problems as Diagnostic[]) : []
}

export function formatCANID(message: Pick<DBCMessage, 'id' | 'extended'>) {
  return `0x${message.id
    .toString(16)
    .toUpperCase()
    .padStart(message.extended ? 8 : 3, '0')}`
}

// signalBits returns the payload bits a signal covers, numbering bit i of
// byte b as 8*b+i, from its least to its most significant bit. Big-endian
// signals start at their most significant bit and continue at bit 7 of the
// next byte.
export function signalBits(signal: Pick<DBCSignal, 'start_bit' | 'size' | 'byte_order'>) {
  const bits = new Array<number>(signal.size)
  if (signal.byte_order === 'little_endian') {
    for (let i = 0; i < signal.size; i++) bits[i] = signal.start_bit + i
    return bits
  }
  let pos = signal.start_bit
  for (let i = signal.size - 1; i >= 0; i--) {
    bits[i] = pos
    pos = pos % 8 === 0 ? pos + 15 : pos - 1
  }
  return bits
}

export type MuxRange = { low: number; high: number }
export type MuxCondition = { switch: string; ranges: MuxRange[] }
export type MuxSwitch = { signal: DBCSignal; values: number[]; hex: boolean }

export type MuxState = { shown: MuxSwitch[]; chosen: Map<string, number>; present: Set<string> }

export type MuxLayout = {
  switches: MuxSwitch[]
  conditions: Map<string, MuxCondition[]>
  resolve: (picked: Record<string, number>) => MuxState
}

const maxExpandedRange = 64

export function muxLayout(signals: DBCSignal[]): MuxLayout {
  const root =
    signals.find((s) => s.multiplexer && s.multiplex_value === null && !s.multiplex_ranges?.length) ??
    signals.find((s) => s.multiplexer)

  const conditions = new Map<string, MuxCondition[]>()
  for (const s of signals) conditions.set(s.name, muxConditions(s, root && root.name !== s.name ? root.name : null))

  const values = new Map<string, Set<number>>()
  for (const cs of conditions.values()) {
    for (const c of cs) {
      const set = values.get(c.switch) ?? new Set<number>()
      for (const r of c.ranges) {
        if (r.high - r.low < maxExpandedRange) for (let v = r.low; v <= r.high; v++) set.add(v)
        else set.add(r.low).add(r.high)
      }
      values.set(c.switch, set)
    }
  }

  const depth = new Map<string, number>()
  const depthOf = (name: string, seen: Set<string>): number => {
    const known = depth.get(name)
    if (known !== undefined) return known
    if (seen.has(name)) return 0
    seen.add(name)
    const d = Math.max(0, ...(conditions.get(name) ?? []).map((c) => depthOf(c.switch, seen) + 1))
    depth.set(name, d)
    return d
  }

  const switches = signals
    .filter((s) => s.multiplexer)
    .map((s) => {
      const vs = [...(values.get(s.name) ?? [])].sort((a, b) => a - b)
      return { signal: s, values: vs, hex: vs.some((v) => v >= 16) }
    })
    .sort((a, b) => depthOf(a.signal.name, new Set()) - depthOf(b.signal.name, new Set()))

  const resolve = (picked: Record<string, number>): MuxState => {
    const chosen = new Map<string, number>()
    const present = new Set<string>()
    const shown: MuxSwitch[] = []
    for (const sw of switches) {
      if (!conditionsHold(conditions.get(sw.signal.name) ?? [], present, chosen)) continue
      present.add(sw.signal.name)
      if (sw.values.length === 0) continue
      const pick = picked[sw.signal.name]
      chosen.set(sw.signal.name, pick !== undefined && sw.values.includes(pick) ? pick : sw.values[0])
      shown.push(sw)
    }
    return { shown, chosen, present }
  }

  return { switches, conditions, resolve }
}

function muxConditions(signal: DBCSignal, root: string | null): MuxCondition[] {
  if (signal.multiplex_ranges?.length) {
    const bySwitch = new Map<string, MuxCondition>()
    for (const r of signal.multiplex_ranges) {
      const c = bySwitch.get(r.switch) ?? { switch: r.switch, ranges: [] }
      c.ranges.push({ low: r.low, high: r.high })
      bySwitch.set(r.switch, c)
    }
    return [...bySwitch.values()]
  }
  if (signal.multiplex_value !== null && root) {
    return [{ switch: root, ranges: [{ low: signal.multiplex_value, high: signal.multiplex_value }] }]
  }
  return []
}

export function conditionsHold(conditions: MuxCondition[], present: Set<string>, chosen: Map<string, number>) {
  return conditions.every((c) => {
    const v = chosen.get(c.switch)
    return present.has(c.switch) && v !== undefined && c.ranges.some((r) => v >= r.low && v <= r.high)
  })
}

export function formatMuxValue(sw: Pick<MuxSwitch, 'signal' | 'hex'> | undefined, value: number) {
  if (!sw?.hex) return String(value)
  const digits = Math.min(16, Math.max(2, Math.ceil(sw.signal.size / 4)))
  return `0x${value.toString(16).toUpperCase().padStart(digits, '0')}`
}
