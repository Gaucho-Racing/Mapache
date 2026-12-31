import type { MetricQuery } from '@/lib/query'

export type WidgetKind = 'timeseries' | 'value' | 'bars' | 'table' | 'map' | 'video' | 'note'
export type MapStyle = 'track' | 'streets' | 'satellite'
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
  mapStyle?: MapStyle
}

export const widgetKinds: { value: WidgetKind; label: string }[] = [
  { value: 'timeseries', label: 'Timeseries' },
  { value: 'value', label: 'Value' },
  { value: 'bars', label: 'Bars' },
  { value: 'table', label: 'Table' },
  { value: 'map', label: 'Map' },
  { value: 'video', label: 'Video' },
  { value: 'note', label: 'Note' },
]

export const mapStyles: { value: MapStyle; label: string }[] = [
  { value: 'track', label: 'Track only' },
  { value: 'streets', label: 'Streets' },
  { value: 'satellite', label: 'Satellite' },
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
export function normalizeWidget(saved: Widget, savedColumns = gridColumns): Widget {
  const w: Widget = (saved.kind as string) === 'route' ? { ...saved, kind: 'map' } : saved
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

const feet = 3.28084
const speed1s = 'mapache.speed.rollup(avg, 1s).fill(linear)'

const tile = (w: Omit<Widget, 'kind' | 'width' | 'height'> & { width?: number }): Widget => ({
  kind: 'value',
  width: 1,
  height: 2,
  ...w,
})

// exampleWidgets is a starter dashboard built on what a phone records on a
// drive: GPS, phone health and weather.
export const exampleWidgets: Widget[] = [
  tile({
    id: 'top-speed',
    title: 'Top speed',
    reducer: 'max',
    unit: 'mph',
    decimals: 0,
    queries: [
      { name: 'a', expr: 'max:mapache.speed', hidden: true },
      { name: 'b', expr: `$a * ${mph}` },
    ],
    labels: { b: 'Max' },
  }),
  tile({
    id: 'avg-speed',
    title: 'Avg speed',
    reducer: 'last',
    unit: 'mph',
    decimals: 0,
    queries: [
      { name: 'a', expr: speed1s, hidden: true },
      { name: 'b', expr: `integral($a) / integral($a > 0.5) * ${mph}` },
    ],
    labels: { b: 'While moving' },
  }),
  tile({
    id: 'distance',
    title: 'Distance',
    reducer: 'last',
    unit: 'mi',
    decimals: 2,
    queries: [
      { name: 'a', expr: speed1s, hidden: true },
      { name: 'b', expr: 'integral($a) / 1609.34' },
    ],
    labels: { b: 'Driven' },
  }),
  tile({
    id: 'moving-time',
    title: 'Moving time',
    reducer: 'last',
    unit: 'min',
    decimals: 1,
    queries: [
      { name: 'a', expr: speed1s, hidden: true },
      { name: 'b', expr: 'integral($a > 0.5) / 60' },
    ],
    labels: { b: 'Above 1 mph' },
  }),
  tile({
    id: 'climb',
    title: 'Climb',
    reducer: 'last',
    unit: 'ft',
    decimals: 0,
    queries: [
      { name: 'a', expr: 'ewma(mapache.location.altitude.rollup(avg, 1s).fill(linear), 10s)', hidden: true },
      { name: 'b', expr: `cumsum(clamp_min(diff($a), 0)) * ${feet}` },
    ],
    labels: { b: 'Total ascent' },
  }),
  tile({
    id: 'battery',
    title: 'Battery',
    reducer: 'last',
    unit: '%',
    decimals: 0,
    queries: [{ name: 'a', expr: 'last:phone.battery.level' }],
    labels: { a: 'Phone' },
    thresholds: [
      { at: 0, severity: 'critical' },
      { at: 20, severity: 'warning' },
      { at: 40, severity: 'good' },
    ],
  }),
  tile({
    id: 'thermal',
    width: 2,
    title: 'Thermal state',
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
  }),
  {
    id: 'speed',
    title: 'Speed',
    kind: 'timeseries',
    width: 5,
    height: 6,
    unit: 'mph',
    queries: [
      { name: 'a', expr: 'avg:mapache.speed', hidden: true },
      { name: 'b', expr: `$a * ${mph}` },
      { name: 'c', expr: 'ewma($b, 30s)' },
    ],
    labels: { b: 'Speed', c: '30 s average' },
  },
  {
    id: 'map',
    title: 'Map',
    kind: 'map',
    mapStyle: 'streets',
    width: 3,
    height: 6,
    unit: 'mph',
    decimals: 0,
    queries: [
      { name: 'lat', expr: 'avg:mapache.location.latitude' },
      { name: 'lon', expr: 'avg:mapache.location.longitude' },
      { name: 's', expr: 'avg:mapache.speed', hidden: true },
      { name: 'mph', expr: `$s * ${mph}` },
    ],
  },
  {
    id: 'video',
    title: 'Video',
    kind: 'video',
    width: 4,
    height: 6,
    queries: [],
  },
  {
    id: 'g-forces',
    title: 'G-forces',
    width: 4,
    height: 6,
    kind: 'timeseries',
    unit: 'g',
    queries: [
      { name: 'v', expr: speed1s, hidden: true },
      { name: 'c', expr: 'mapache.location.heading.rollup(avg, 1s).fill(last)', hidden: true },
      { name: 'turn', expr: 'diff($c)', hidden: true },
      { name: 'lon', expr: 'ewma(derivative($v), 3s) / 9.81' },
      {
        name: 'lat',
        expr: 'clamp(ewma(if($v > 3, $v * ($turn - 360 * round($turn / 360)) * 0.0174533, 0), 3s) / 9.81, -1.5, 1.5)',
      },
    ],
    labels: { lon: 'Braking and acceleration', lat: 'Cornering' },
  },
  {
    id: 'elevation',
    title: 'Elevation',
    width: 4,
    height: 5,
    kind: 'timeseries',
    unit: 'ft',
    queries: [
      { name: 'a', expr: `avg:mapache.location.altitude * ${feet}` },
      { name: 'b', expr: `p95:phone.gps.altitude_accuracy * ${feet}` },
    ],
    labels: { a: 'Elevation', b: 'Vertical accuracy (p95)' },
  },
  {
    id: 'phone-health',
    title: 'Phone health',
    width: 4,
    height: 5,
    kind: 'table',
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
    id: 'speed-bands',
    title: 'Time by speed',
    width: 4,
    height: 4,
    kind: 'bars',
    reducer: 'avg',
    unit: '%',
    decimals: 0,
    queries: [
      { name: 'a', expr: 'avg:mapache.speed', hidden: true },
      { name: 'm', expr: `$a * ${mph}`, hidden: true },
      { name: 'stopped', expr: '100 * ($m < 2)' },
      { name: 'slow', expr: '100 * ($m >= 2 && $m < 25)' },
      { name: 'mid', expr: '100 * ($m >= 25 && $m < 45)' },
      { name: 'fast', expr: '100 * ($m >= 45)' },
    ],
    labels: { stopped: 'Stopped', slow: 'Under 25 mph', mid: '25 to 45 mph', fast: '45 mph and up' },
  },
  {
    id: 'heading',
    title: 'Direction of travel',
    width: 4,
    height: 4,
    kind: 'bars',
    reducer: 'avg',
    unit: '%',
    decimals: 0,
    queries: [
      { name: 'c', expr: 'avg:mapache.location.heading', hidden: true },
      { name: 'n', expr: '100 * ($c >= 315 || $c < 45)' },
      { name: 'e', expr: '100 * ($c >= 45 && $c < 135)' },
      { name: 's', expr: '100 * ($c >= 135 && $c < 225)' },
      { name: 'w', expr: '100 * ($c >= 225 && $c < 315)' },
    ],
    labels: { n: 'North', e: 'East', s: 'South', w: 'West' },
  },
  {
    id: 'conditions',
    title: 'Conditions',
    width: 5,
    height: 2,
    kind: 'value',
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
  tile({
    id: 'gps-fix',
    title: 'GPS fix',
    reducer: 'last',
    unit: 'm',
    decimals: 0,
    queries: [{ name: 'a', expr: 'avg:phone.gps.accuracy' }],
    labels: { a: '' },
    thresholds: [
      { at: 0, severity: 'good' },
      { at: 10, severity: 'warning' },
      { at: 25, severity: 'serious' },
    ],
  }),
  {
    id: 'about',
    title: 'About this dashboard',
    width: 2,
    height: 2,
    kind: 'note',
    queries: [],
    text: 'Built from what the Mapache app records on a phone. Press play on the timeline to replay a drive.',
  },
  {
    id: 'cpu',
    title: 'Mapache app CPU',
    width: 8,
    height: 3,
    kind: 'timeseries',
    unit: '%',
    interval: '10s',
    queries: [
      { name: 'a', expr: 'avg:phone.cpu.app' },
      { name: 'b', expr: 'moving_max(avg:phone.cpu.app, 1m)' },
    ],
    labels: { a: 'CPU', b: '1 min peak' },
  },
]
