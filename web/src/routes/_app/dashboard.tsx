import { createFileRoute } from '@tanstack/react-router'
import { Check, ChevronDown } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { ThemeToggle } from '@/components/app/theme-toggle'
import { Heatmap } from '@/components/charts/heatmap'
import { LineChart } from '@/components/charts/line-chart'
import { formatClock } from '@/components/charts/scale'
import {
  SESSION_ELAPSED_SECONDS,
  brake,
  cellSegments,
  cellTemps,
  cellsPerSegment,
  faults,
  gTrace,
  lapTable,
  lastSeconds,
  live,
  maxCellTemp,
  power,
  sectors,
  sessions,
  speed,
  throttle,
  time,
  type SessionRow,
} from '@/components/dashboard/mock-data'
import { LiveDot, StatusIcon, StatusLabel } from '@/components/dashboard/status'
import { TrackMap } from '@/components/dashboard/track-map'
import { PedalBar, Readout, SegmentMeter, ShiftLights, TractionCircle } from '@/components/hud/instruments'
import { Panel } from '@/components/hud/panel'
import { TimingBar, TimingValue } from '@/components/hud/timing'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/_app/dashboard')({
  component: Dashboard,
})

const ranges = [
  { label: 'Last 2 min', seconds: 120 },
  { label: 'Last 10 min', seconds: 600 },
  { label: 'Full session', seconds: SESSION_ELAPSED_SECONDS },
]

function Dashboard() {
  const [range, setRange] = useState(ranges[0])
  const [hover, setHover] = useState<number | null>(null)
  const x = lastSeconds(time, range.seconds)
  const currentSpeed = speed[speed.length - 1]

  return (
    <>
      <TimingStrip />

      <div className="space-y-3 p-3 md:p-4">
        <div className="flex flex-wrap items-center gap-2">
          <span className="mr-1 label-mono">Window</span>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="sm" className="font-mono text-xs uppercase">
                {range.label}
                <ChevronDown className="text-muted-foreground" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-44">
              {ranges.map((r) => (
                <DropdownMenuItem key={r.label} onSelect={() => setRange(r)} className="font-mono text-xs uppercase">
                  <span className="flex-1">{r.label}</span>
                  {r === range && <Check className="stroke-3" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
          <span className="mr-1 ml-3 label-mono">Session</span>
          <Button variant="outline" size="sm" className="font-mono text-xs uppercase">
            {live.session}
            <ChevronDown className="text-muted-foreground" />
          </Button>
        </div>

        <div className="grid gap-3 xl:grid-cols-12">
          <Panel label="Driver cluster" channel="VDM · 50 Hz" framed className="xl:col-span-5">
            <div className="flex h-full flex-col gap-5">
              <ShiftLights rpm={live.rpm} max={live.maxRpm} />
              <div className="flex flex-1 gap-5">
                <div className="flex flex-1 flex-col justify-between gap-5">
                  <div className="flex items-end justify-between gap-4">
                    <Readout label="Speed" value={currentSpeed.toFixed(1)} unit="mph" size="xl" />
                    <div className="flex size-20 shrink-0 flex-col items-center justify-center border border-border-strong">
                      <span className="font-display text-5xl leading-none font-bold">{live.gear}</span>
                      <span className="mt-1 label-mono">Gear</span>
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
                  <div className="grid grid-cols-3 gap-px border bg-border">
                    <Stat label="Motor" value={live.rpm.toLocaleString()} unit="rpm" />
                    <Stat label="Motor temp" value={live.motorTemp.toFixed(1)} unit="°C" />
                    <Stat label="Inverter" value={live.inverterTemp.toFixed(1)} unit="°C" />
                  </div>
                </div>
                <div className="flex gap-3">
                  <PedalBar label="Thr" value={throttle[throttle.length - 1]} color="var(--series-1)" />
                  <PedalBar label="Brk" value={brake[brake.length - 1]} color="var(--series-2)" />
                </div>
              </div>
            </div>
          </Panel>

          <Panel label="Track" channel="GPS · 10 Hz" meta={`Lap ${live.lap}`} className="xl:col-span-4">
            <div className="flex h-full flex-col gap-3">
              <div className="min-h-44 flex-1">
                <TrackMap progress={0.52} sectors={sectors.map((s) => s.timing)} />
              </div>
              <div className="grid grid-cols-3 gap-px border bg-border">
                {sectors.map((s) => (
                  <div key={s.label} className="space-y-1.5 bg-panel px-3 py-2">
                    <div className="label-mono">{s.label}</div>
                    <TimingValue value={s.time} timing={s.timing} className="font-display text-lg font-semibold" />
                    <TimingBar timing={s.timing} />
                  </div>
                ))}
              </div>
            </div>
          </Panel>

          <Panel label="Energy" channel="BCU · 10 Hz" className="xl:col-span-3">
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
              <div className="grid grid-cols-2 gap-px border bg-border">
                <Stat label="Pack" value={live.packVoltage.toFixed(1)} unit="V" />
                <Stat label="Current" value={live.packCurrent.toFixed(1)} unit="A" />
                <Stat label="Drive" value={power.drive.toFixed(1)} unit="kW" />
                <Stat label="Regen" value={power.regen.toFixed(1)} unit="kW" />
                <Stat label="Peak" value={power.peak.toFixed(1)} unit="kW" />
                <Stat label="Per lap" value={power.perLap.toFixed(2)} unit="kWh" />
                <Stat label="Max cell" value={maxCellTemp.toFixed(1)} unit="°C" />
                <Stat label="Est. laps" value="11" />
              </div>
            </div>
          </Panel>
        </div>

        <div className="grid gap-3 xl:grid-cols-12">
          <Panel label="Telemetry" channel="Speed · pedals" meta={range.label} className="xl:col-span-8">
            <div className="space-y-4">
              <div>
                <div className="mb-1 label-mono">Speed · mph</div>
                <LineChart
                  x={x}
                  series={[
                    {
                      key: 'speed',
                      label: 'Speed',
                      color: 'var(--series-1)',
                      values: lastSeconds(speed, range.seconds),
                    },
                  ]}
                  domain={[0, 80]}
                  unit="mph"
                  decimals={1}
                  height={190}
                  showXAxis={false}
                  hover={hover}
                  onHover={setHover}
                />
              </div>
              <div>
                <div className="mb-1 label-mono">Pedal travel · %</div>
                <LineChart
                  x={x}
                  series={[
                    {
                      key: 'throttle',
                      label: 'Throttle',
                      color: 'var(--series-1)',
                      values: lastSeconds(throttle, range.seconds),
                    },
                    {
                      key: 'brake',
                      label: 'Brake',
                      color: 'var(--series-2)',
                      values: lastSeconds(brake, range.seconds),
                    },
                  ]}
                  domain={[0, 100]}
                  unit="%"
                  height={150}
                  hover={hover}
                  onHover={setHover}
                />
              </div>
            </div>
          </Panel>

          <Panel label="Event log" meta={`${faults.length} events`} className="xl:col-span-4" bodyClassName="p-0">
            <ul className="divide-y">
              {faults.map((fault) => (
                <li key={fault.message} className="flex gap-3 px-4 py-3">
                  <StatusIcon severity={fault.severity} className="mt-0.5" />
                  <div className="min-w-0 flex-1 space-y-1">
                    <div className="flex items-center gap-2">
                      <StatusLabel severity={fault.severity} />
                      <span className="label-mono">{fault.source}</span>
                      <span className="ml-auto font-mono text-xs text-subtle-foreground tabular-nums">
                        T+{fault.at}
                      </span>
                    </div>
                    <p className="text-sm text-muted-foreground">{fault.message}</p>
                  </div>
                </li>
              ))}
            </ul>
          </Panel>
        </div>

        <div className="grid gap-3 xl:grid-cols-12">
          <Panel
            label="Cell temperatures"
            channel="BCU · 1 Hz"
            meta={`${cellSegments * cellsPerSegment} cells · max ${maxCellTemp.toFixed(1)} °C`}
            className="xl:col-span-7"
          >
            <Heatmap
              values={cellTemps}
              rows={cellSegments}
              columns={cellsPerSegment}
              domain={[32, 42]}
              rowLabel={(row) => `SEG ${row + 1}`}
              cellLabel={(row, column) => `Cell ${row + 1}-${String(column + 1).padStart(2, '0')}`}
              format={(v) => `${v.toFixed(1)} °C`}
            />
          </Panel>

          <Panel label="Lap times" meta={`Best ${live.bestLap}`} className="xl:col-span-5" bodyClassName="p-0">
            <table className="w-full font-mono text-sm tabular-nums">
              <thead>
                <tr className="border-b">
                  {['Lap', 'Time', 'S1', 'S2', 'S3'].map((h) => (
                    <th key={h} className="px-4 py-2 text-left label-mono font-medium">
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
            <div className="flex flex-wrap gap-4 border-t px-4 py-2.5">
              <Legend className="bg-timing-best">Fastest</Legend>
              <Legend className="bg-timing-personal">Personal best</Legend>
              <Legend className="bg-timing-slower">Slower</Legend>
            </div>
          </Panel>
        </div>

        <Panel label="Recent sessions" meta={`${sessions.length} sessions`} bodyClassName="p-0">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b">
                  {['Session', 'Driver', 'Laps', 'Duration', 'Best lap', 'Status', 'Date'].map((h, i) => (
                    <th
                      key={h}
                      className={cn('px-4 py-2 label-mono font-medium', i >= 2 && i <= 4 ? 'text-right' : 'text-left')}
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
          </div>
        </Panel>
      </div>
    </>
  )
}

function TimingStrip() {
  return (
    <header className="sticky top-0 z-20 border-b bg-panel/90 backdrop-blur">
      <div className="flex h-14 items-stretch overflow-x-auto">
        <div className="flex shrink-0 items-center gap-3 border-r px-4">
          <span className="font-display text-lg font-bold tracking-wide">{live.vehicle}</span>
          <span className="hidden text-sm text-muted-foreground sm:inline">{live.session}</span>
          <span className="flex items-center gap-1.5 bg-status-good/15 px-2 py-0.5 font-mono text-[10px] font-semibold tracking-widest text-status-good uppercase">
            <LiveDot className="size-1.5" />
            Live
          </span>
        </div>
        <StripCell label="Lap">{live.lap}</StripCell>
        <StripCell label="Last">{live.lastLap}</StripCell>
        <StripCell label="Best">
          <TimingValue value={live.bestLap} timing="best" />
        </StripCell>
        <StripCell label="Delta">
          <span className={live.delta < 0 ? 'text-timing-personal' : 'text-timing-slower'}>
            {live.delta < 0 ? '−' : '+'}
            {Math.abs(live.delta).toFixed(2)}
          </span>
        </StripCell>
        <StripCell label="Elapsed">{formatClock(SESSION_ELAPSED_SECONDS)}</StripCell>
        <div className="ml-auto flex shrink-0 items-center gap-4 border-l px-4">
          <div className="hidden items-center gap-2 lg:flex" title="Cellular link quality">
            <div className="flex items-end gap-0.5">
              {[1, 2, 3, 4, 5].map((bar) => (
                <span
                  key={bar}
                  className={cn('w-1', bar <= live.linkQuality ? 'bg-foreground' : 'bg-muted')}
                  style={{ height: 4 + bar * 2.5 }}
                />
              ))}
            </div>
            <span className="font-mono text-xs text-muted-foreground tabular-nums">{live.latencyMs} ms</span>
          </div>
          <ThemeToggle />
        </div>
      </div>
      <div className="h-0.5 bg-linear-to-r from-gr-pink via-gr-purple to-transparent" />
    </header>
  )
}

function StripCell({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex shrink-0 flex-col justify-center border-r px-4">
      <span className="label-mono text-[9.5px]">{label}</span>
      <span className="font-display text-lg leading-tight font-semibold tabular-nums">{children}</span>
    </div>
  )
}

function Stat({ label, value, unit }: { label: string; value: string; unit?: string }) {
  return (
    <div className="bg-panel px-3 py-2.5">
      <div className="label-mono">{label}</div>
      <div className="font-display text-xl font-semibold tabular-nums">
        {value}
        {unit && <span className="ml-1 font-mono text-[10px] font-normal text-muted-foreground">{unit}</span>}
      </div>
    </div>
  )
}

function Legend({ className, children }: { className: string; children: ReactNode }) {
  return (
    <span className="flex items-center gap-1.5 label-mono">
      <span className={cn('h-0.5 w-3', className)} />
      {children}
    </span>
  )
}

function SessionStatus({ status }: { status: SessionRow['status'] }) {
  if (status === 'live') {
    return (
      <span className="inline-flex items-center gap-1.5 font-mono text-[11px] font-semibold tracking-widest text-status-good uppercase">
        <LiveDot className="size-1.5" />
        Live
      </span>
    )
  }
  if (status === 'aborted') {
    return (
      <span className="inline-flex items-center gap-1.5 font-mono text-[11px] tracking-widest uppercase">
        <StatusIcon severity="warning" className="size-3.5" />
        Aborted
      </span>
    )
  }
  return <span className="font-mono text-[11px] tracking-widest text-muted-foreground uppercase">Complete</span>
}
