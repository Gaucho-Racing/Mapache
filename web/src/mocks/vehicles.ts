export type VehicleStatus = 'live' | 'idle' | 'archived'
export type NodeHealth = 'online' | 'degraded' | 'offline'

export type Vehicle = {
  id: string
  name: string
  season: number
  status: VehicleStatus
  lastSeen: string
  sessions: number
  laps: number
  distance: number
  signals: number
  config: string
  nodes: { name: string; health: NodeHealth }[]
}

const nodes = (health: Partial<Record<string, NodeHealth>> = {}) =>
  ['VDM', 'BCU', 'Inverter', 'Pedals', 'IMU', 'GPS', 'Dash', 'Wheels'].map((name) => ({
    name,
    health: health[name] ?? 'online',
  }))

const offline = () => nodes().map((n) => ({ ...n, health: 'offline' as const }))

export const vehicles: Vehicle[] = [
  {
    id: 'gr26',
    name: 'GR26',
    season: 2026,
    status: 'live',
    lastSeen: 'Now',
    sessions: 48,
    laps: 1212,
    distance: 924,
    signals: 412,
    config: 'dbc 26.4.1',
    nodes: nodes({ Inverter: 'degraded' }),
  },
  {
    id: 'gr25',
    name: 'GR25',
    season: 2025,
    status: 'idle',
    lastSeen: '3 days ago',
    sessions: 131,
    laps: 3870,
    distance: 2611,
    signals: 368,
    config: 'dbc 25.9.0',
    nodes: offline(),
  },
  {
    id: 'gr24',
    name: 'GR24',
    season: 2024,
    status: 'archived',
    lastSeen: 'Jun 2024',
    sessions: 96,
    laps: 2604,
    distance: 1730,
    signals: 291,
    config: 'dbc 24.6.2',
    nodes: offline(),
  },
]

export const defaultVehicle = vehicles[0]

export function findVehicle(id: string) {
  return vehicles.find((v) => v.id === id)
}
