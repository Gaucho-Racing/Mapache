import type { DashboardDocument, WidgetPlacement } from './doc'

export type Preset = { id: string; name: string; summary: string; document: DashboardDocument }

// How a preset is named in the address, next to saved dashboards' IDs.
export const presetKey = (id: string) => `preset-${id}`

type Cell = [use: string, x: number, y: number, w: number, h: number, params?: Record<string, unknown>]

const layout = (cells: Cell[]): DashboardDocument => ({
  widgets: cells.map(([use, x, y, w, h, params = {}], i): WidgetPlacement => {
    return { key: `${use}-${i + 1}`, use: `gr.${use}@1.0.0`, params, at: { x, y, w, h } }
  }),
})

const DRIVER = ['vdm.speed', 'pedals.apps1', 'pedals.brake_front']
const PACK = ['bcu.soc', 'bcu.pack_voltage', 'bcu.pack_current', 'bcu.cell_temp_max']
const HANDLING = ['imu.accel_lat', 'imu.accel_long', 'vdm.yaw_rate']

const review = layout([
  ['traces', 0, 0, 8, 6, { signals: DRIVER }],
  ['track', 8, 0, 4, 6],
  ['laps', 0, 6, 4, 6],
  ['delta', 4, 6, 5, 4],
  ['values', 9, 6, 3, 4, { signals: [...DRIVER, 'imu.accel_lat'] }],
  ['friction', 4, 10, 3, 4, { lateral: 'imu.accel_lat', longitudinal: 'imu.accel_long' }],
  ['moments', 7, 10, 5, 4],
])

// Built into the app and never saved: saving one makes a personal dashboard.
export const PRESETS: Preset[] = [
  {
    id: 'overview',
    name: 'Vehicle overview',
    summary: 'The whole car at a glance',
    document: layout([
      ['driver-cluster', 0, 0, 5, 6],
      ['track', 5, 0, 4, 6],
      ['energy', 9, 0, 3, 6],
      ['traces', 0, 6, 8, 7, { signals: ['vdm.speed', 'pedals.apps1', 'pedals.apps2', 'pedals.brake_front'] }],
      ['event-log', 8, 6, 4, 7],
      ['laps', 0, 13, 5, 6],
      ['snapshot', 5, 13, 4, 6],
      ['state-timeline', 9, 13, 3, 6, { signals: ['dash.driver_mode', 'bcu.imd_ok'] }],
      ['cell-temperatures', 0, 19, 7, 5],
      ['recent-sessions', 7, 19, 5, 5],
    ]),
  },
  { id: 'driver-review', name: 'Driver review', summary: 'Where time was won and lost', document: review },
  {
    id: 'endurance',
    name: 'Endurance',
    summary: 'Pace, energy and faults over a long run',
    document: layout([
      ['laps', 0, 0, 5, 6],
      ['traces', 5, 0, 7, 6, { title: 'Energy', signals: ['bcu.soc', 'bcu.cell_temp_max', 'inv.motor_temp'] }],
      ['delta', 0, 6, 5, 4],
      ['traces', 5, 6, 7, 4, { title: 'Pace', signals: ['vdm.speed'] }],
      ['energy', 0, 10, 4, 6],
      ['alerts', 4, 10, 4, 6, { notes: true }],
      ['track', 8, 10, 4, 6],
    ]),
  },
  {
    id: 'pit-wall',
    name: 'Pit wall',
    summary: 'Big numbers, laps and alerts',
    document: layout([
      ['values', 0, 0, 4, 4, { signals: [...DRIVER, 'bcu.soc'] }],
      ['laps', 4, 0, 4, 8],
      ['alerts', 8, 0, 4, 4],
      ['track', 0, 4, 4, 4],
      ['moments', 8, 4, 4, 4],
    ]),
  },
  {
    id: 'onboard',
    name: 'Onboard',
    summary: 'Video next to the data',
    document: layout([
      ['media', 0, 0, 7, 6],
      ['track', 7, 0, 5, 6],
      ['traces', 0, 6, 9, 4, { signals: DRIVER }],
      ['values', 9, 6, 3, 4, { signals: DRIVER }],
    ]),
  },
  {
    id: 'electrical',
    name: 'Electrical',
    summary: 'Accumulator health and load',
    document: layout([
      ['traces', 0, 0, 9, 7, { title: 'Accumulator', signals: PACK }],
      ['values', 9, 0, 3, 4, { signals: PACK }],
      ['alerts', 9, 4, 3, 5],
      ['laps', 0, 7, 5, 5],
      ['traces', 5, 7, 4, 5, { title: 'Driver load', signals: ['vdm.speed', 'pedals.apps1'] }],
      ['state-timeline', 0, 12, 12, 3, { signals: ['bcu.imd_ok', 'dash.driver_mode'] }],
    ]),
  },
  {
    id: 'vehicle-dynamics',
    name: 'Vehicle dynamics',
    summary: 'Grip, balance and rotation',
    document: layout([
      ['traces', 0, 0, 8, 7, { signals: HANDLING }],
      ['friction', 8, 0, 4, 5, { lateral: 'imu.accel_lat', longitudinal: 'imu.accel_long' }],
      ['track', 8, 5, 4, 5],
      ['moments', 0, 7, 4, 5],
      ['delta', 4, 7, 4, 5],
    ]),
  },
]
