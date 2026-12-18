export type Channel = {
  key: string
  label: string
  node: string
  unit: string
  decimals: number
  domain: [number, number]
  at: (t: number) => number
}

const wave = (t: number, period: number, phase = 0) => Math.sin((t / period) * Math.PI * 2 + phase)
const jitter = (t: number, amount: number) => (Math.abs(Math.sin(t * 91.7) * 43758.5453) % 1) * amount * 2 - amount

const speed = (t: number) => 38 + 22 * wave(t, 26) + 8 * wave(t, 9, 1) + jitter(t, 0.8)

export const channels: Channel[] = [
  { key: 'speed', label: 'Speed', node: 'VDM', unit: 'mph', decimals: 1, domain: [0, 80], at: speed },
  {
    key: 'rpm',
    label: 'Motor speed',
    node: 'Inverter',
    unit: 'rpm',
    decimals: 0,
    domain: [0, 6500],
    at: (t) => speed(t) * 82 + jitter(t, 40),
  },
  {
    key: 'throttle',
    label: 'Throttle',
    node: 'Pedals',
    unit: '%',
    decimals: 0,
    domain: [0, 100],
    at: (t) => Math.max(0, Math.min(100, 55 + 60 * wave(t, 26, 0.6) + jitter(t, 3))),
  },
  {
    key: 'brake',
    label: 'Brake pressure',
    node: 'Pedals',
    unit: 'bar',
    decimals: 1,
    domain: [0, 60],
    at: (t) => Math.max(0, -48 * wave(t, 26, 0.6) - 12 + jitter(t, 1)),
  },
  {
    key: 'pack-v',
    label: 'Pack voltage',
    node: 'BCU',
    unit: 'V',
    decimals: 1,
    domain: [440, 560],
    at: (t) => 512 - 14 * wave(t, 26, 0.6) + jitter(t, 0.6),
  },
  {
    key: 'pack-a',
    label: 'Pack current',
    node: 'BCU',
    unit: 'A',
    decimals: 1,
    domain: [-60, 220],
    at: (t) => 80 + 110 * wave(t, 26, 0.6) + jitter(t, 4),
  },
  {
    key: 'motor-temp',
    label: 'Motor temp',
    node: 'Inverter',
    unit: '°C',
    decimals: 1,
    domain: [40, 90],
    at: (t) => 68 + 1.5 * wave(t, 60) + jitter(t, 0.2),
  },
  {
    key: 'cell-max',
    label: 'Max cell temp',
    node: 'BCU',
    unit: '°C',
    decimals: 1,
    domain: [25, 60],
    at: (t) => 41.2 + 0.6 * wave(t, 80) + jitter(t, 0.1),
  },
]

export const link = { transport: 'LTE', carrier: 'Band 66', rssi: -71, latency: 42, loss: 0.3, throughput: 186 }

export type NodeHealth = 'online' | 'degraded' | 'offline'

export const nodes: { name: string; health: NodeHealth; rate: number; note?: string }[] = [
  { name: 'VDM', health: 'online', rate: 100 },
  { name: 'BCU', health: 'online', rate: 10 },
  { name: 'Inverter', health: 'degraded', rate: 100, note: 'DC bus ripple above 4%' },
  { name: 'Pedals', health: 'online', rate: 200 },
  { name: 'IMU', health: 'online', rate: 100 },
  { name: 'GPS', health: 'online', rate: 10 },
  { name: 'Dash', health: 'online', rate: 20 },
  { name: 'Wheels', health: 'online', rate: 100 },
]

const frameSources = [
  { node: 'Pedals', id: 0x0a0, signal: 'pedals.apps1', channel: 'throttle' },
  { node: 'VDM', id: 0x0b4, signal: 'vdm.speed', channel: 'speed' },
  { node: 'Inverter', id: 0x0c1, signal: 'inv.motor_rpm', channel: 'rpm' },
  { node: 'BCU', id: 0x1a2, signal: 'bcu.pack_voltage', channel: 'pack-v' },
  { node: 'Pedals', id: 0x0a1, signal: 'pedals.brake_front', channel: 'brake' },
  { node: 'BCU', id: 0x1a3, signal: 'bcu.pack_current', channel: 'pack-a' },
  { node: 'Inverter', id: 0x0c4, signal: 'inv.motor_temp', channel: 'motor-temp' },
  { node: 'BCU', id: 0x1b0, signal: 'bcu.cell_temp_max', channel: 'cell-max' },
]

export const FRAME_SECONDS = 0.05

export function frame(index: number) {
  const source = frameSources[index % frameSources.length]
  const t = index * FRAME_SECONDS
  const channel = channels.find((c) => c.key === source.channel)!
  return {
    index,
    t,
    node: source.node,
    id: `0x${source.id.toString(16).toUpperCase().padStart(3, '0')}`,
    signal: source.signal,
    value: channel.at(t).toFixed(channel.decimals),
    unit: channel.unit,
  }
}
