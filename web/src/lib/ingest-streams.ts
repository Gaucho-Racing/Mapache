import type { Connection, Device, Vehicle } from '@/lib/core'
import { formatAgo } from '@/lib/format'
import type { StreamActivity, Transport } from '@/lib/ingest'

const LIVE_MS = 2 * 60_000

// A stream is one device's uploads for one vehicle over one transport. A
// connection that never uploaded still gets a row, with no transport.
export type StreamRow = {
  id: string
  vehicleID: string
  deviceID: string
  transport: Transport | null
  activity?: StreamActivity
  connection?: Connection
  device?: Device
  vehicle?: Vehicle
}

export function streamID(vehicleID: string, deviceID: string, transport: Transport | null) {
  return `${vehicleID}:${deviceID}:${transport ?? ''}`
}

export function buildStreams(streams: StreamActivity[], devices: Device[], vehicles: Vehicle[]): StreamRow[] {
  const deviceOf = new Map(devices.map((d) => [d.id, d]))
  const vehicleOf = new Map(vehicles.map((v) => [v.id, v]))
  const connectionOf = new Map(
    devices.flatMap((d) => d.connections.map((c) => [`${c.vehicle_id}:${c.device_id}`, c] as const)),
  )
  const rows: StreamRow[] = streams.map((s) => ({
    id: streamID(s.vehicle_id, s.device_id, s.transport),
    vehicleID: s.vehicle_id,
    deviceID: s.device_id,
    transport: s.transport,
    activity: s,
    connection: connectionOf.get(`${s.vehicle_id}:${s.device_id}`),
    device: deviceOf.get(s.device_id),
    vehicle: vehicleOf.get(s.vehicle_id),
  }))
  const seen = new Set(streams.map((s) => `${s.vehicle_id}:${s.device_id}`))
  for (const [key, c] of connectionOf) {
    if (seen.has(key)) continue
    rows.push({
      id: streamID(c.vehicle_id, c.device_id, null),
      vehicleID: c.vehicle_id,
      deviceID: c.device_id,
      transport: null,
      connection: c,
      device: deviceOf.get(c.device_id),
      vehicle: vehicleOf.get(c.vehicle_id),
    })
  }
  return rows
}

export function isLive(row: StreamRow, now = Date.now()) {
  const last = row.activity?.last_at
  return !!last && now - Date.parse(last) < LIVE_MS
}

export function lastSeen(row: StreamRow) {
  const last = row.activity?.last_at
  return last ? formatAgo(last) : 'Never'
}

export function deviceName(row: StreamRow) {
  return row.device?.name ?? row.connection?.device_name ?? row.deviceID
}

export function vehicleName(row: StreamRow) {
  return row.vehicle?.name ?? row.vehicleID
}
