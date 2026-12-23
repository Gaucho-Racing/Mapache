import { useMemo } from 'react'
import { Heatmap } from '@/components/charts/heatmap'
import { cellSegments, cellTemps, cellsPerSegment, maxCellTemp, sessions } from '@/components/dashboard/mock-data'
import { SessionStatus } from '@/components/dashboard/status'
import { PedalBar, Readout, SegmentMeter, ShiftLights, TractionCircle } from '@/components/hud/instruments'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { cn } from '@/lib/utils'
import { useReadings, visibleReadings } from '../kit'
import type { Latest, Series } from '../query'
import { indexByName } from '../sample'
import type { ViewState } from '../view'
import { defineWidget, type WidgetProps } from '../widget'

type NoParams = Record<string, never>
type Readings = { series: ReturnType<typeof indexByName<Series>>; before: ReturnType<typeof indexByName<Latest>> }

// Queries of these panels: the first span's series, then the reading before it.
function useIndexed(data: WidgetProps<NoParams>['data']): Readings {
  return useMemo(
    () => ({ series: indexByName<Series>(data.data[0]), before: indexByName<Latest>(data.data[1]) }),
    [data],
  )
}

const show = (value: number | null | undefined, decimals = 0) => (value == null ? '–' : value.toFixed(decimals))
const percent = (value: number | null | undefined, max: number) =>
  Math.min(Math.max(((value ?? 0) / max) * 100, 0), 100)

const MAX_RPM = 6500
const MAX_BRAKE = 60
const DRIVER = [
  'vdm.speed',
  'vdm.yaw_rate',
  'inv.motor_rpm',
  'inv.motor_temp',
  'imu.accel_lat',
  'imu.accel_long',
  'pedals.apps1',
  'pedals.brake_front',
]
const ENERGY = ['bcu.soc', 'bcu.pack_voltage', 'bcu.pack_current', 'bcu.cell_temp_max', 'bcu.cell_voltage_min']

function DriverCluster({ view, data }: WidgetProps<NoParams>) {
  const { series, before } = useIndexed(data)
  const r = useReadings(view, series, before, DRIVER)
  return (
    <Panel title="Driver cluster" channel="VDM · 50 Hz" className="h-full">
      <div className="flex h-full flex-col gap-5">
        <ShiftLights rpm={r['inv.motor_rpm'] ?? 0} max={MAX_RPM} />
        <div className="flex flex-1 gap-5">
          <div className="flex flex-1 flex-col justify-between gap-5">
            <Readout label="Speed" value={show(r['vdm.speed'], 1)} unit="mph" size="xl" />
            <div className="flex items-center gap-4">
              <div className="size-28 shrink-0">
                <TractionCircle points={[{ lat: r['imu.accel_lat'] ?? 0, long: r['imu.accel_long'] ?? 0 }]} />
              </div>
              <div className="grid flex-1 grid-cols-2 gap-x-4 gap-y-3">
                <Readout label="Lat g" value={show(r['imu.accel_lat'], 2)} size="sm" />
                <Readout label="Long g" value={show(r['imu.accel_long'], 2)} size="sm" />
              </div>
            </div>
            <StatGrid className="grid-cols-3">
              <Stat label="Motor" value={show(r['inv.motor_rpm'])} unit="rpm" />
              <Stat label="Motor temp" value={show(r['inv.motor_temp'], 1)} unit="°C" />
              <Stat label="Yaw" value={show(r['vdm.yaw_rate'], 1)} unit="deg/s" />
            </StatGrid>
          </div>
          <div className="flex gap-3">
            <PedalBar label="Thr" value={percent(r['pedals.apps1'], 100)} color="var(--series-1)" />
            <PedalBar label="Brk" value={percent(r['pedals.brake_front'], MAX_BRAKE)} color="var(--series-2)" />
          </div>
        </div>
      </div>
    </Panel>
  )
}

function Energy({ view, data }: WidgetProps<NoParams>) {
  const { series, before } = useIndexed(data)
  const r = useReadings(view, series, before, ENERGY)
  const volts = r['bcu.pack_voltage']
  const amps = r['bcu.pack_current']
  return (
    <Panel title="Energy" channel="BCU · 10 Hz" className="h-full">
      <div className="flex h-full flex-col justify-between gap-5">
        <div className="space-y-3">
          <Readout label="State of charge" value={show(r['bcu.soc'], 1)} unit="%" />
          <SegmentMeter value={r['bcu.soc'] ?? 0} />
        </div>
        <StatGrid className="grid-cols-2">
          <Stat label="Pack" value={show(volts, 1)} unit="V" />
          <Stat label="Current" value={show(amps, 1)} unit="A" />
          <Stat label="Power" value={show(volts == null || amps == null ? null : (volts * amps) / 1000, 1)} unit="kW" />
          <Stat label="Max cell" value={show(r['bcu.cell_temp_max'], 1)} unit="°C" />
          <Stat label="Min cell" value={show(r['bcu.cell_voltage_min'], 2)} unit="V" />
        </StatGrid>
      </div>
    </Panel>
  )
}

// The next two still show fixed sample content: per-cell readings and past
// sessions have no query yet.

function CellTemperatures() {
  return (
    <Panel
      title="Cell temperatures"
      channel="BCU · 1 Hz"
      meta={`${cellSegments * cellsPerSegment} cells · max ${maxCellTemp.toFixed(1)} °C`}
      className="h-full"
      bodyClassName="min-h-0 overflow-auto"
    >
      <Heatmap
        values={cellTemps}
        rows={cellSegments}
        columns={cellsPerSegment}
        domain={[32, 42]}
        rowLabel={(row) => `Seg ${row + 1}`}
        cellLabel={(row, column) => `Cell ${row + 1}-${String(column + 1).padStart(2, '0')}`}
        format={(v) => `${v.toFixed(1)} °C`}
      />
    </Panel>
  )
}

function RecentSessions() {
  return (
    <Panel
      title="Recent sessions"
      meta={`${sessions.length} sessions`}
      className="h-full"
      bodyClassName="min-h-0 overflow-auto px-0 pb-0"
    >
      <table className="w-full text-sm">
        <thead>
          <tr className="border-y bg-muted/40">
            {['Session', 'Driver', 'Laps', 'Duration', 'Best lap', 'Status', 'Date'].map((h, i) => (
              <th
                key={h}
                className={cn(
                  'px-4 py-2 text-xs font-medium text-muted-foreground',
                  i >= 2 && i <= 4 ? 'text-right' : 'text-left',
                )}
              >
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y">
          {sessions.map((s) => (
            <tr key={s.name} className="hover:bg-muted/50">
              <td className="px-4 py-2.5 font-medium whitespace-nowrap">{s.name}</td>
              <td className="px-4 py-2.5 whitespace-nowrap text-muted-foreground">{s.driver}</td>
              <td className="px-4 py-2.5 text-right font-mono tabular-nums">{s.laps}</td>
              <td className="px-4 py-2.5 text-right font-mono tabular-nums">{s.duration}</td>
              <td className="px-4 py-2.5 text-right font-mono tabular-nums">{s.best}</td>
              <td className="px-4 py-2.5">
                <SessionStatus status={s.status} />
              </td>
              <td className="px-4 py-2.5 whitespace-nowrap text-muted-foreground">{s.date}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Panel>
  )
}

function Media({ params }: WidgetProps<{ title?: string }>) {
  return (
    <Panel title={params.title || 'Onboard video'} className="h-full">
      <div className="flex h-full items-center justify-center rounded-lg border border-dashed text-sm text-muted-foreground">
        No footage covers this session.
      </div>
    </Panel>
  )
}

const shared = { version: '1.0.0', params: { type: 'object', properties: {} }, defaults: {} } as const

const firstSpan = (view: ViewState): ViewState => ({ ...view, spans: view.spans.slice(0, 1) })

export const driverCluster = defineWidget<NoParams>({
  ...shared,
  id: 'gr.driver-cluster',
  name: 'Driver cluster',
  summary: 'Speed, motor, g and pedals at the cursor.',
  size: { w: 5, h: 6 },
  watch: ['spans', 'domain', 'view'],
  data: (view) => visibleReadings(firstSpan(view), DRIVER),
  Component: DriverCluster,
})

export const energy = defineWidget<NoParams>({
  ...shared,
  id: 'gr.energy',
  name: 'Energy',
  summary: 'Accumulator state at the cursor.',
  size: { w: 3, h: 6 },
  watch: ['spans', 'domain', 'view'],
  data: (view) => visibleReadings(firstSpan(view), ENERGY),
  Component: Energy,
})

export const cellTemperatures = defineWidget<NoParams>({
  ...shared,
  id: 'gr.cell-temperatures',
  name: 'Cell temperatures',
  summary: 'Every cell in the accumulator. Sample data for now.',
  size: { w: 7, h: 5 },
  watch: ['spans'],
  data: () => [],
  Component: CellTemperatures,
})

export const recentSessions = defineWidget<NoParams>({
  ...shared,
  id: 'gr.recent-sessions',
  name: 'Recent sessions',
  summary: 'The last few sessions. Sample data for now.',
  size: { w: 12, h: 4 },
  watch: ['spans'],
  data: () => [],
  Component: RecentSessions,
})

export const media = defineWidget<{ title?: string }>({
  ...shared,
  id: 'gr.media',
  name: 'Onboard video',
  summary: 'Footage in step with the cursor. Video is not supported yet.',
  params: { type: 'object', properties: { title: { type: 'string', title: 'Title' } } },
  size: { w: 6, h: 5 },
  watch: ['spans'],
  data: () => [],
  Component: Media,
})
