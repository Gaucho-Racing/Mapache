import { useQueries, useQuery } from '@tanstack/react-query'
import { canBusesQuery, canVersionQuery, type DBCMessage, type DBCSignal } from '@/lib/can'
import type { SignalInfo } from '@/lib/signals'

export type CANSource = {
  message: DBCMessage
  signal: DBCSignal
  databaseID: string
  databaseName: string
  versionID: string
  versionNumber: number
  buses: string[]
}

// useCANSources finds the DBC message and signal each signal was decoded
// from, through the CAN Database versions the vehicle's buses have used.
export function useCANSources(orgID: string, vehicleID: string, signals: SignalInfo[]) {
  const buses = useQuery(canBusesQuery(orgID, vehicleID))
  const versions = new Map<string, { databaseID: string; databaseName: string; number: number; buses: string[] }>()
  for (const bus of buses.data ?? []) {
    for (const a of bus.assignments) {
      const entry = versions.get(a.version.id) ?? {
        databaseID: a.database.id,
        databaseName: a.database.name,
        number: a.version.number,
        buses: [],
      }
      if (!entry.buses.includes(bus.name)) entry.buses.push(bus.name)
      versions.set(a.version.id, entry)
    }
  }
  const used = [...new Set(signals.map((s) => s.can_schema_id))].filter((id) => versions.has(id))
  const details = useQueries({
    queries: used.map((id) => canVersionQuery(orgID, versions.get(id)!.databaseID, id)),
  })

  const sources = new Map<string, CANSource>()
  details.forEach((q, i) => {
    const version = versions.get(used[i])!
    for (const message of q.data?.definition.messages ?? []) {
      for (const signal of message.signals ?? []) {
        sources.set(`${used[i]}/${signal.mapache_signal}`, {
          message,
          signal,
          databaseID: version.databaseID,
          databaseName: version.databaseName,
          versionID: used[i],
          versionNumber: version.number,
          buses: version.buses,
        })
      }
    }
  })
  return (s: SignalInfo) => (s.can_schema_id ? sources.get(`${s.can_schema_id}/${s.name}`) : undefined)
}
