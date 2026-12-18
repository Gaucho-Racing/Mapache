export type NodeHealth = 'online' | 'degraded' | 'offline'

// Telemetry summary per vehicle slug, standing in for the query service. Only
// the seeded dev cars have any; every other vehicle has no data yet.
export type Telemetry = {
  live: boolean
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

const bySlug: Record<string, Telemetry> = {
  gr26: {
    live: true,
    lastSeen: 'Now',
    sessions: 48,
    laps: 1212,
    distance: 924,
    signals: 412,
    config: 'dbc 26.4.1',
    nodes: nodes({ Inverter: 'degraded' }),
  },
  gr25: {
    live: false,
    lastSeen: '3 days ago',
    sessions: 131,
    laps: 3870,
    distance: 2611,
    signals: 368,
    config: 'dbc 25.9.0',
    nodes: offline(),
  },
  gr24: {
    live: false,
    lastSeen: 'Jun 2024',
    sessions: 96,
    laps: 2604,
    distance: 1730,
    signals: 291,
    config: 'dbc 24.6.2',
    nodes: offline(),
  },
}

export function telemetryFor(slug: string): Telemetry | undefined {
  return bySlug[slug]
}
