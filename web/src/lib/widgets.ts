import type { MetricQuery } from '@/lib/query'

export type WidgetKind = 'timeseries' | 'value' | 'bars' | 'table' | 'route' | 'note'
export type Reducer = 'last' | 'avg' | 'min' | 'max' | 'sum'
export type Severity = 'good' | 'warning' | 'serious' | 'critical'
export type Threshold = { at: number; severity: Severity }

export type Widget = {
  id: string
  title: string
  kind: WidgetKind
  queries: MetricQuery[]
  width: number
  // height is in grid rows.
  height: number
  interval?: string
  unit?: string
  decimals?: number
  reducer?: Reducer
  columns?: Reducer[]
  thresholds?: Threshold[]
  mapping?: Record<string, string>
  labels?: Record<string, string>
  units?: Record<string, string>
  text?: string
}

export const widgetKinds: { value: WidgetKind; label: string }[] = [
  { value: 'timeseries', label: 'Timeseries' },
  { value: 'value', label: 'Value' },
  { value: 'bars', label: 'Bars' },
  { value: 'table', label: 'Table' },
  { value: 'route', label: 'Route' },
  { value: 'note', label: 'Note' },
]

export const reducers: { value: Reducer; label: string }[] = [
  { value: 'last', label: 'Last' },
  { value: 'avg', label: 'Avg' },
  { value: 'min', label: 'Min' },
  { value: 'max', label: 'Max' },
  { value: 'sum', label: 'Sum' },
]

export const gridColumns = 8
export const maxRows = 16
export const rowHeight = 56
export const gridGap = 16

// minSize is the smallest footprint a widget stays readable at: a single
// stat or a note fits one cell, charts and tables need room for axes and rows.
export function minSize(w: Pick<Widget, 'kind' | 'queries'>): { width: number; height: number } {
  switch (w.kind) {
    case 'value': {
      const shown = w.queries.filter((q) => !q.hidden).length
      return shown <= 1 ? { width: 1, height: 1 } : { width: Math.min(gridColumns, shown), height: 2 }
    }
    case 'note':
      return { width: 1, height: 1 }
    case 'bars':
      return { width: 2, height: 2 }
    default:
      return { width: 2, height: 3 }
  }
}

const legacyRows: Record<string, number> = { sm: 3, md: 5, lg: 7 }

// normalizeWidget upgrades layouts saved before heights were grid rows,
// whether they used named sizes or pixels, and rescales widths saved on a
// grid with a different number of columns.
export function normalizeWidget(w: Widget, savedColumns = gridColumns): Widget {
  const raw: unknown = w.height
  const rows =
    typeof raw === 'string'
      ? (legacyRows[raw] ?? 5)
      : typeof raw === 'number' && raw > maxRows
        ? Math.round((raw + 60 + gridGap) / (rowHeight + gridGap))
        : typeof raw === 'number'
          ? raw
          : 5
  const min = minSize(w)
  const width = Number.isFinite(w.width) ? Math.round((w.width * gridColumns) / savedColumns) : gridColumns / 2
  return {
    ...w,
    width: Math.min(gridColumns, Math.max(min.width, width)),
    height: Math.min(maxRows, Math.max(min.height, Math.round(rows))),
  }
}

export function reduce(values: number[], reducer: Reducer) {
  let n = 0
  let sum = 0
  let min = Infinity
  let max = -Infinity
  let last = Number.NaN
  for (const v of values) {
    if (!Number.isFinite(v)) continue
    n++
    sum += v
    if (v < min) min = v
    if (v > max) max = v
    last = v
  }
  if (n === 0) return Number.NaN
  switch (reducer) {
    case 'last':
      return last
    case 'avg':
      return sum / n
    case 'min':
      return min
    case 'max':
      return max
    case 'sum':
      return sum
  }
}

export function severityOf(value: number, thresholds: Threshold[] | undefined): Severity | null {
  if (!thresholds?.length || !Number.isFinite(value)) return null
  let hit: Severity | null = null
  for (const t of [...thresholds].sort((a, b) => a.at - b.at)) if (value >= t.at) hit = t.severity
  return hit
}

export const newWidgetId = () => `w${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`

const mph = 2.23694

// exampleWidgets is a starter dashboard built on what a phone records on a
// drive: GPS, phone health and weather.
export const exampleWidgets: Widget[] = [
  {
    id: 'top-speed',
    title: 'Top speed',
    kind: 'value',
    width: 2,
    height: 3,
    reducer: 'max',
    unit: 'mph',
    decimals: 0,
    queries: [
      { name: 'a', expr: 'max:phone.gps.speed', hidden: true },
      { name: 'b', expr: `$a * ${mph}` },
    ],
    labels: { b: 'Top speed' },
  },
  {
    id: 'distance',
    title: 'Distance',
    kind: 'value',
    width: 2,
    height: 3,
    reducer: 'last',
    unit: 'mi',
    decimals: 2,
    queries: [
      { name: 'a', expr: 'phone.gps.speed.rollup(avg, 1s).fill(linear)', hidden: true },
      { name: 'b', expr: 'integral($a) / 1609.34' },
    ],
    labels: { b: 'Distance' },
  },
  {
    id: 'moving-time',
    title: 'Moving time',
    kind: 'value',
    width: 2,
    height: 3,
    reducer: 'last',
    unit: 'min',
    decimals: 1,
    queries: [
      { name: 'a', expr: 'phone.gps.speed.rollup(avg, 1s).fill(linear)', hidden: true },
      { name: 'b', expr: 'integral($a > 0.5) / 60' },
    ],
    labels: { b: 'Moving time' },
  },
  {
    id: 'thermal',
    title: 'Phone thermal state',
    kind: 'value',
    width: 2,
    height: 3,
    reducer: 'max',
    decimals: 0,
    queries: [{ name: 'a', expr: 'max:phone.thermal.state' }],
    labels: { a: 'Hottest' },
    mapping: { '0': 'Nominal', '1': 'Fair', '2': 'Serious', '3': 'Critical' },
    thresholds: [
      { at: 0, severity: 'good' },
      { at: 1, severity: 'warning' },
      { at: 2, severity: 'serious' },
      { at: 3, severity: 'critical' },
    ],
  },
  {
    id: 'speed',
    title: 'Speed',
    kind: 'timeseries',
    width: 5,
    height: 7,
    unit: 'mph',
    queries: [
      { name: 'a', expr: 'avg:phone.gps.speed', hidden: true },
      { name: 'b', expr: `$a * ${mph}` },
      { name: 'c', expr: 'ewma($b, 30s)' },
    ],
    labels: { b: 'Speed', c: '30 s average' },
  },
  {
    id: 'route',
    title: 'Route by speed',
    kind: 'route',
    width: 3,
    height: 7,
    unit: 'mph',
    decimals: 0,
    queries: [
      { name: 'lat', expr: 'avg:phone.gps.latitude' },
      { name: 'lon', expr: 'avg:phone.gps.longitude' },
      { name: 's', expr: 'avg:phone.gps.speed', hidden: true },
      { name: 'mph', expr: `$s * ${mph}` },
    ],
  },
  {
    id: 'accel',
    title: 'Longitudinal acceleration',
    kind: 'timeseries',
    width: 4,
    height: 5,
    unit: 'g',
    queries: [
      { name: 'a', expr: 'derivative(ewma(avg:phone.gps.speed.fill(linear), 5s))', hidden: true },
      { name: 'b', expr: '$a / 9.81' },
    ],
    labels: { b: 'Longitudinal g' },
  },
  {
    id: 'speed-bands',
    title: 'Time by speed',
    kind: 'bars',
    width: 4,
    height: 5,
    reducer: 'avg',
    unit: '%',
    decimals: 0,
    queries: [
      { name: 'a', expr: 'avg:phone.gps.speed', hidden: true },
      { name: 'm', expr: `$a * ${mph}`, hidden: true },
      { name: 'stopped', expr: '100 * ($m < 2)' },
      { name: 'slow', expr: '100 * ($m >= 2 && $m < 25)' },
      { name: 'mid', expr: '100 * ($m >= 25 && $m < 45)' },
      { name: 'fast', expr: '100 * ($m >= 45)' },
    ],
    labels: { stopped: 'Stopped', slow: 'Under 25 mph', mid: '25 to 45 mph', fast: '45 mph and up' },
  },
  {
    id: 'elevation',
    title: 'Elevation',
    kind: 'timeseries',
    width: 4,
    height: 5,
    unit: 'ft',
    queries: [
      { name: 'a', expr: 'avg:phone.gps.altitude * 3.28084' },
      { name: 'b', expr: 'p95:phone.gps.altitude_accuracy * 3.28084' },
    ],
    labels: { a: 'Elevation', b: 'Vertical accuracy (p95)' },
  },
  {
    id: 'cpu',
    title: 'Mapache app CPU',
    kind: 'timeseries',
    width: 4,
    height: 5,
    unit: '%',
    interval: '10s',
    queries: [
      { name: 'a', expr: 'avg:phone.cpu.app' },
      { name: 'b', expr: 'moving_max(avg:phone.cpu.app, 1m)' },
    ],
    labels: { a: 'CPU', b: '1 min peak' },
  },
  {
    id: 'phone-health',
    title: 'Phone health',
    kind: 'table',
    width: 4,
    height: 5,
    columns: ['min', 'avg', 'max', 'last'],
    decimals: 1,
    queries: [
      { name: 'cpu', expr: 'avg:phone.cpu.app' },
      { name: 'mem', expr: 'avg:phone.memory.app_used / 1000000' },
      { name: 'storage', expr: 'avg:phone.storage.free / 1000000000' },
      { name: 'battery', expr: 'avg:phone.battery.level' },
      { name: 'gps', expr: 'avg:phone.gps.accuracy' },
    ],
    labels: { cpu: 'App CPU', mem: 'App memory', storage: 'Free storage', battery: 'Battery', gps: 'GPS accuracy' },
    units: { cpu: '%', mem: 'MB', storage: 'GB', battery: '%', gps: 'm' },
  },
  {
    id: 'conditions',
    title: 'Conditions',
    kind: 'value',
    width: 4,
    height: 3,
    reducer: 'last',
    decimals: 0,
    queries: [
      { name: 'temp', expr: 'last:weather.temperature * 9 / 5 + 32' },
      { name: 'feels', expr: 'last:weather.apparent_temperature * 9 / 5 + 32' },
      { name: 'humidity', expr: 'last:weather.humidity' },
      { name: 'clouds', expr: 'last:weather.cloud_cover' },
    ],
    labels: { temp: 'Temperature', feels: 'Feels like', humidity: 'Humidity', clouds: 'Cloud cover' },
    units: { temp: '°F', feels: '°F', humidity: '%', clouds: '%' },
  },
]
