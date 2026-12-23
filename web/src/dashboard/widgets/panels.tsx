import type { ReactNode } from 'react'
import { Heatmap } from '@/components/charts/heatmap'
import {
  brake,
  cellSegments,
  cellTemps,
  cellsPerSegment,
  faults,
  gTrace,
  lapTable,
  live,
  maxCellTemp,
  power,
  sectors,
  sessions,
  speed,
  throttle,
} from '@/components/dashboard/mock-data'
import { SessionStatus, StatusIcon, StatusLabel } from '@/components/dashboard/status'
import { TrackMap } from '@/components/dashboard/track-map'
import { PedalBar, Readout, SegmentMeter, ShiftLights, TractionCircle } from '@/components/hud/instruments'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { TimingBar, TimingValue } from '@/components/hud/timing'
import { cn } from '@/lib/utils'

// Ported as they were; they still render shared mock data rather than
// declaring queries, until the signals they show exist in the query layer.

export function DriverCluster() {
  const currentSpeed = speed[speed.length - 1]
  return (
    <Panel title="Driver cluster" channel="VDM · 50 Hz" className="h-full">
      <div className="flex h-full flex-col gap-5">
        <ShiftLights rpm={live.rpm} max={live.maxRpm} />
        <div className="flex flex-1 gap-5">
          <div className="flex flex-1 flex-col justify-between gap-5">
            <div className="flex items-end justify-between gap-4">
              <Readout label="Speed" value={currentSpeed.toFixed(1)} unit="mph" size="xl" />
              <div className="flex size-20 shrink-0 flex-col items-center justify-center rounded-lg border bg-panel-raised">
                <span className="font-display text-5xl leading-none font-bold">{live.gear}</span>
                <span className="mt-1 text-[11px] text-muted-foreground">Gear</span>
              </div>
            </div>
            <div className="flex items-center gap-4">
              <div className="size-28 shrink-0">
                <TractionCircle points={gTrace} />
              </div>
              <div className="grid flex-1 grid-cols-2 gap-x-4 gap-y-3">
                <Readout label="Lat g" value={gTrace[gTrace.length - 1].lat.toFixed(2)} size="sm" />
                <Readout label="Long g" value={gTrace[gTrace.length - 1].long.toFixed(2)} size="sm" />
                <Readout label="Steer" value="14" unit="deg" size="sm" />
                <Readout label="Yaw" value="18.2" unit="deg/s" size="sm" />
              </div>
            </div>
            <StatGrid className="grid-cols-3">
              <Stat label="Motor" value={live.rpm.toLocaleString()} unit="rpm" />
              <Stat label="Motor temp" value={live.motorTemp.toFixed(1)} unit="°C" />
              <Stat label="Inverter" value={live.inverterTemp.toFixed(1)} unit="°C" />
            </StatGrid>
          </div>
          <div className="flex gap-3">
            <PedalBar label="Thr" value={throttle[throttle.length - 1]} color="var(--series-1)" />
            <PedalBar label="Brk" value={brake[brake.length - 1]} color="var(--series-2)" />
          </div>
        </div>
      </div>
    </Panel>
  )
}

export function Track() {
  return (
    <Panel title="Track" channel="GPS · 10 Hz" meta={`Lap ${live.lap}`} className="h-full">
      <div className="flex h-full flex-col gap-3">
        <div className="min-h-44 flex-1">
          <TrackMap progress={0.52} sectors={sectors.map((s) => s.timing)} />
        </div>
        <StatGrid className="grid-cols-3">
          {sectors.map((s) => (
            <div key={s.label} className="space-y-1.5 bg-panel px-3 py-2">
              <div className="text-xs text-muted-foreground">{s.label}</div>
              <TimingValue value={s.time} timing={s.timing} className="font-display text-lg font-semibold" />
              <TimingBar timing={s.timing} />
            </div>
          ))}
        </StatGrid>
      </div>
    </Panel>
  )
}

export function Energy() {
  return (
    <Panel title="Energy" channel="BCU · 10 Hz" className="h-full">
      <div className="flex h-full flex-col justify-between gap-5">
        <div className="space-y-3">
          <Readout label="State of charge" value={String(live.soc)} unit="%" />
          <SegmentMeter value={live.soc} />
          <div className="flex justify-between font-mono text-[10px] text-subtle-foreground">
            <span>0</span>
            <span>−12% this session</span>
            <span>100</span>
          </div>
        </div>
        <StatGrid className="grid-cols-2">
          <Stat label="Pack" value={live.packVoltage.toFixed(1)} unit="V" />
          <Stat label="Current" value={live.packCurrent.toFixed(1)} unit="A" />
          <Stat label="Drive" value={power.drive.toFixed(1)} unit="kW" />
          <Stat label="Regen" value={power.regen.toFixed(1)} unit="kW" />
          <Stat label="Peak" value={power.peak.toFixed(1)} unit="kW" />
          <Stat label="Per lap" value={power.perLap.toFixed(2)} unit="kWh" />
          <Stat label="Max cell" value={maxCellTemp.toFixed(1)} unit="°C" />
          <Stat label="Est. laps" value="11" />
        </StatGrid>
      </div>
    </Panel>
  )
}

export function EventLog() {
  return (
    <Panel
      title="Event log"
      meta={`${faults.length} events`}
      className="h-full"
      bodyClassName="min-h-0 overflow-y-auto px-0 pb-0"
    >
      <ul className="divide-y border-t">
        {faults.map((fault) => (
          <li key={fault.message} className="flex gap-3 px-4 py-3">
            <StatusIcon severity={fault.severity} className="mt-0.5" />
            <div className="min-w-0 flex-1 space-y-1">
              <div className="flex items-center gap-2">
                <StatusLabel severity={fault.severity} />
                <span className="font-mono text-[11px] text-muted-foreground">{fault.source}</span>
                <span className="ml-auto font-mono text-xs text-subtle-foreground tabular-nums">T+{fault.at}</span>
              </div>
              <p className="text-sm text-muted-foreground">{fault.message}</p>
            </div>
          </li>
        ))}
      </ul>
    </Panel>
  )
}

export function CellTemperatures() {
  return (
    <Panel
      title="Cell temperatures"
      channel="BCU · 1 Hz"
      meta={`${cellSegments * cellsPerSegment} cells · max ${maxCellTemp.toFixed(1)} °C`}
      className="h-full"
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

export function LapTimes() {
  return (
    <Panel
      title="Lap times"
      meta={`Best ${live.bestLap}`}
      className="h-full"
      bodyClassName="flex min-h-0 flex-col px-0 pb-0"
    >
      <div className="min-h-0 flex-1 overflow-y-auto">
        <table className="w-full font-mono text-sm tabular-nums">
          <thead>
            <tr className="border-y bg-muted/40">
              {['Lap', 'Time', 'S1', 'S2', 'S3'].map((h) => (
                <th key={h} className="px-4 py-2 text-left text-xs font-medium text-muted-foreground">
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody className="divide-y">
            {lapTable.map((lap) => (
              <tr key={lap.lap} className="hover:bg-muted/50">
                <td className="px-4 py-2 text-muted-foreground">{lap.lap}</td>
                <td className="px-4 py-2">
                  <TimingValue value={lap.time} timing={lap.timing} className="font-semibold" />
                </td>
                {lap.sectors.map(([value, timing], i) => (
                  <td key={i} className="px-4 py-2">
                    <TimingValue value={value} timing={timing} />
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="flex flex-wrap gap-4 border-t px-4 py-3">
        <Legend className="bg-timing-best">Fastest</Legend>
        <Legend className="bg-timing-personal">Personal best</Legend>
        <Legend className="bg-timing-slower">Slower</Legend>
      </div>
    </Panel>
  )
}

export function RecentSessions() {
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

function Legend({ className, children }: { className: string; children: ReactNode }) {
  return (
    <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
      <span className={cn('h-0.5 w-3', className)} />
      {children}
    </span>
  )
}
