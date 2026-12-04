export type QueryResult = {
  columns: { key: string; label: string; unit?: string; decimals: number }[]
  rows: Record<string, number>[]
  x: string
  unit: string
  domain: [number, number]
  elapsedMs: number
  scannedRows: number
}

export type SavedQuery = {
  id: string
  name: string
  author: string
  updated: string
  sql: string
  result: QueryResult
}

const laps = Array.from({ length: 23 }, (_, i) => i + 1)

export const savedQueries: SavedQuery[] = [
  {
    id: 'temps',
    name: 'Motor vs inverter temp by lap',
    author: 'Maya Okafor',
    updated: '2 hours ago',
    sql: `SELECT
  lap,
  avg(inv.motor_temp)    AS motor,
  avg(inv.inverter_temp) AS inverter
FROM signals
WHERE vehicle = {vehicle}
  AND session = 'Endurance practice'
GROUP BY lap
ORDER BY lap`,
    result: {
      columns: [
        { key: 'lap', label: 'Lap', decimals: 0 },
        { key: 'motor', label: 'Motor', unit: '°C', decimals: 1 },
        { key: 'inverter', label: 'Inverter', unit: '°C', decimals: 1 },
      ],
      rows: laps.map((lap) => ({
        lap,
        motor: 52 + 17 * (1 - Math.exp(-lap / 8)) + Math.sin(lap * 1.7) * 0.6,
        inverter: 41 + 11 * (1 - Math.exp(-lap / 10)) + Math.sin(lap * 2.3) * 0.4,
      })),
      x: 'lap',
      unit: '°C',
      domain: [40, 80],
      elapsedMs: 84,
      scannedRows: 4_812_300,
    },
  },
  {
    id: 'energy',
    name: 'Energy per lap',
    author: 'Priya Shah',
    updated: 'Yesterday',
    sql: `SELECT
  lap,
  sum(bcu.pack_voltage * bcu.pack_current) / 3.6e6 AS kwh
FROM signals
WHERE vehicle = {vehicle}
  AND session = 'Endurance practice'
GROUP BY lap
ORDER BY lap`,
    result: {
      columns: [
        { key: 'lap', label: 'Lap', decimals: 0 },
        { key: 'kwh', label: 'Energy', unit: 'kWh', decimals: 3 },
      ],
      rows: laps.map((lap) => ({ lap, kwh: 0.41 + Math.sin(lap * 0.9) * 0.02 - (lap === 1 ? 0.05 : 0) })),
      x: 'lap',
      unit: 'kWh',
      domain: [0.3, 0.5],
      elapsedMs: 61,
      scannedRows: 1_204_800,
    },
  },
  {
    id: 'slip',
    name: 'Rear wheel slip by lap',
    author: 'Jordan Chen',
    updated: 'Nov 29',
    sql: `SELECT
  lap,
  max((wheels.rl_speed - vdm.speed) / vdm.speed) * 100 AS peak_slip,
  avg((wheels.rl_speed - vdm.speed) / vdm.speed) * 100 AS avg_slip
FROM signals
WHERE vehicle = {vehicle}
  AND session = 'Endurance practice'
  AND vdm.speed > 5
GROUP BY lap
ORDER BY lap`,
    result: {
      columns: [
        { key: 'lap', label: 'Lap', decimals: 0 },
        { key: 'peak_slip', label: 'Peak slip', unit: '%', decimals: 1 },
        { key: 'avg_slip', label: 'Avg slip', unit: '%', decimals: 1 },
      ],
      rows: laps.map((lap) => ({
        lap,
        peak_slip: 11 + Math.sin(lap * 1.3) * 2.5 + (lap > 15 ? 1.5 : 0),
        avg_slip: 3.2 + Math.sin(lap * 0.7) * 0.5,
      })),
      x: 'lap',
      unit: '%',
      domain: [0, 20],
      elapsedMs: 142,
      scannedRows: 9_640_100,
    },
  },
]

export const tables = [
  { name: 'signals', rows: '2.1B', columns: ['time', 'vehicle', 'session', 'lap', 'name', 'value'] },
  { name: 'sessions', rows: '275', columns: ['id', 'vehicle', 'name', 'type', 'started_at', 'ended_at'] },
  { name: 'laps', rows: '7.6K', columns: ['session', 'lap', 'started_at', 'duration', 'sectors'] },
  { name: 'events', rows: '18K', columns: ['time', 'vehicle', 'source', 'severity', 'message'] },
]
