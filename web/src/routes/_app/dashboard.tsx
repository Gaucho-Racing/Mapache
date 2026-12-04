import { createFileRoute } from '@tanstack/react-router'
import { Calendar, Check, ChevronDown, Flag } from 'lucide-react'
import { useState } from 'react'
import { ColumnChart } from '@/components/charts/column-chart'
import { Heatmap } from '@/components/charts/heatmap'
import { LineChart } from '@/components/charts/line-chart'
import { formatClock } from '@/components/charts/scale'
import { Sparkline } from '@/components/charts/sparkline'
import { DesignMenu } from '@/components/app/design-menu'
import { ThemeToggle } from '@/components/app/theme-toggle'
import {
  SESSION_ELAPSED_SECONDS,
  brake,
  cellSegments,
  cellTemps,
  cellsPerSegment,
  maxCellTemp,
  faults,
  laps,
  sessions,
  speed,
  stats,
  throttle,
  lastSeconds,
  time,
  type SessionRow,
  type Stat,
} from '@/components/dashboard/mock-data'
import { LiveDot, StatusIcon, StatusLabel } from '@/components/dashboard/status'
import { TrackMap } from '@/components/dashboard/track-map'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Separator } from '@/components/ui/separator'
import { SidebarTrigger } from '@/components/ui/sidebar'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/_app/dashboard')({
  component: Dashboard,
})

const ranges = [
  { label: 'Last 2 minutes', seconds: 120 },
  { label: 'Last 10 minutes', seconds: 600 },
  { label: 'Whole session', seconds: SESSION_ELAPSED_SECONDS },
]

function Dashboard() {
  const best = Math.min(...laps.map((l) => l.seconds))
  const [range, setRange] = useState(ranges[0])
  const x = lastSeconds(time, range.seconds)

  return (
    <>
      <header className="sticky top-0 z-20 flex h-14 shrink-0 items-center gap-2 border-b bg-background/80 px-4 backdrop-blur">
        <SidebarTrigger className="-ml-1" />
        <Separator orientation="vertical" className="mx-1 data-[orientation=vertical]:h-4" />
        <nav className="flex items-center gap-1.5 text-sm">
          <span className="text-muted-foreground">GR26</span>
          <span className="text-muted-foreground">/</span>
          <span className="font-medium">Dashboard</span>
        </nav>
        <div className="ml-auto flex items-center gap-3">
          <div className="hidden items-center gap-2 rounded-md border px-3 py-1 text-xs sm:flex">
            <LiveDot />
            <span className="font-medium">Live</span>
            <span className="text-muted-foreground">Endurance practice</span>
            <span className="text-muted-foreground tabular-nums">{formatClock(SESSION_ELAPSED_SECONDS)}</span>
          </div>
          <DesignMenu />
          <ThemeToggle />
        </div>
      </header>

      <div className="space-y-4 p-4 md:p-6">
        <div className="flex flex-wrap items-center gap-2">
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="sm">
                <Calendar />
                {range.label}
                <ChevronDown className="text-muted-foreground" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-48">
              {ranges.map((r) => (
                <DropdownMenuItem key={r.label} onSelect={() => setRange(r)}>
                  <span className="flex-1">{r.label}</span>
                  {r === range && <Check className="stroke-3" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
          <Button variant="outline" size="sm">
            <Flag />
            Endurance practice
            <ChevronDown className="text-muted-foreground" />
          </Button>
        </div>

        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          {stats.map((stat) => (
            <StatTile key={stat.label} stat={stat} />
          ))}
        </div>

        <div className="grid gap-4 xl:grid-cols-3">
          <Card className="xl:col-span-2">
            <CardHeader>
              <CardTitle>Speed</CardTitle>
              <CardDescription>mph · {range.label.toLowerCase()}</CardDescription>
            </CardHeader>
            <CardContent>
              <LineChart
                x={x}
                series={[
                  { key: 'speed', label: 'Speed', color: 'var(--series-1)', values: lastSeconds(speed, range.seconds) },
                ]}
                domain={[0, 80]}
                height={280}
                unit="mph"
                decimals={1}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Track position</CardTitle>
              <CardDescription>Lap 24 · sector 2</CardDescription>
              <CardAction>
                <Badge variant="outline" className="tabular-nums">
                  {formatClock(best)}.{Math.round((best % 1) * 10)} best
                </Badge>
              </CardAction>
            </CardHeader>
            <CardContent className="flex flex-1 flex-col gap-4">
              <div className="min-h-40 flex-1">
                <TrackMap progress={0.52} />
              </div>
              <dl className="grid grid-cols-3 gap-2 text-center">
                {[
                  ['S1', '24.8'],
                  ['S2', '26.1'],
                  ['S3', '—'],
                ].map(([label, value]) => (
                  <div key={label} className="rounded-md bg-muted/60 px-2 py-1.5">
                    <dt className="text-[11px] text-muted-foreground">{label}</dt>
                    <dd className="text-sm font-medium tabular-nums">{value}</dd>
                  </div>
                ))}
              </dl>
            </CardContent>
          </Card>
        </div>

        <div className="grid gap-4 xl:grid-cols-3">
          <Card className="xl:col-span-2">
            <CardHeader>
              <CardTitle>Pedal inputs</CardTitle>
              <CardDescription>% travel · {range.label.toLowerCase()}</CardDescription>
            </CardHeader>
            <CardContent>
              <LineChart
                x={x}
                series={[
                  {
                    key: 'throttle',
                    label: 'Throttle',
                    color: 'var(--series-1)',
                    values: lastSeconds(throttle, range.seconds),
                  },
                  { key: 'brake', label: 'Brake', color: 'var(--series-2)', values: lastSeconds(brake, range.seconds) },
                ]}
                domain={[0, 100]}
                unit="%"
                height={180}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Faults</CardTitle>
              <CardDescription>This session</CardDescription>
              <CardAction>
                <Button variant="ghost" size="sm" className="-my-1">
                  View all
                </Button>
              </CardAction>
            </CardHeader>
            <CardContent>
              <ul className="divide-y">
                {faults.map((fault) => (
                  <li key={fault.message} className="flex gap-3 py-3 first:pt-0 last:pb-0">
                    <StatusIcon severity={fault.severity} className="mt-0.5" />
                    <div className="min-w-0 flex-1 space-y-0.5">
                      <div className="flex items-center gap-2">
                        <StatusLabel severity={fault.severity} />
                        <span className="text-xs text-muted-foreground">{fault.source}</span>
                        <span className="ml-auto text-xs text-muted-foreground tabular-nums">{fault.at}</span>
                      </div>
                      <p className="text-sm text-muted-foreground">{fault.message}</p>
                    </div>
                  </li>
                ))}
              </ul>
            </CardContent>
          </Card>
        </div>

        <div className="grid gap-4 xl:grid-cols-3">
          <Card className="xl:col-span-2">
            <CardHeader>
              <CardTitle>Cell temperatures</CardTitle>
              <CardDescription>
                {cellSegments * cellsPerSegment} cells across {cellSegments} segments · max {maxCellTemp.toFixed(1)} °C
              </CardDescription>
            </CardHeader>
            <CardContent>
              <Heatmap
                values={cellTemps}
                rows={cellSegments}
                columns={cellsPerSegment}
                domain={[32, 42]}
                rowLabel={(row) => `Seg ${row + 1}`}
                cellLabel={(row, column) => `Cell ${row + 1}-${String(column + 1).padStart(2, '0')}`}
                format={(v) => `${v.toFixed(1)} °C`}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Gap to best lap</CardTitle>
              <CardDescription>Seconds, last {laps.length} laps</CardDescription>
            </CardHeader>
            <CardContent>
              <ColumnChart
                color="var(--series-1)"
                unit="s"
                columns={laps.map((l) => ({
                  key: String(l.lap),
                  label: String(l.lap),
                  value: Number((l.seconds - best).toFixed(1)),
                  tooltip: `Lap ${l.lap} · ${formatClock(l.seconds)}.${Math.round((l.seconds % 1) * 10)}`,
                  note: l.seconds === best ? 'Best' : undefined,
                }))}
              />
            </CardContent>
          </Card>
        </div>

        <Card>
          <CardHeader>
            <CardTitle>Recent sessions</CardTitle>
            <CardAction>
              <Button variant="ghost" size="sm" className="-my-1">
                All sessions
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Session</TableHead>
                  <TableHead>Driver</TableHead>
                  <TableHead className="text-right">Laps</TableHead>
                  <TableHead className="text-right">Duration</TableHead>
                  <TableHead className="text-right">Best lap</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead className="text-right">Date</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {sessions.map((s) => (
                  <TableRow key={s.name}>
                    <TableCell className="font-medium">{s.name}</TableCell>
                    <TableCell className="text-muted-foreground">{s.driver}</TableCell>
                    <TableCell className="text-right tabular-nums">{s.laps}</TableCell>
                    <TableCell className="text-right tabular-nums">{s.duration}</TableCell>
                    <TableCell className="text-right tabular-nums">{s.best}</TableCell>
                    <TableCell>
                      <SessionStatus status={s.status} />
                    </TableCell>
                    <TableCell className="text-right text-muted-foreground">{s.date}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </div>
    </>
  )
}

function StatTile({ stat }: { stat: Stat }) {
  return (
    <Card className="gap-3 py-5">
      <CardHeader className="px-5">
        <CardDescription>{stat.label}</CardDescription>
      </CardHeader>
      <CardContent className="flex items-end justify-between gap-4 px-5">
        <div className="space-y-1">
          <div className="text-3xl font-semibold tracking-tight">
            {stat.value}
            <span className="ml-1 text-base font-normal text-muted-foreground">{stat.unit}</span>
          </div>
          <div className={cn('text-xs', stat.deltaGood ? 'text-text-good' : 'text-muted-foreground')}>{stat.delta}</div>
        </div>
        <Sparkline values={stat.trend} className="h-8 w-24 text-muted-foreground/70" />
      </CardContent>
    </Card>
  )
}

function SessionStatus({ status }: { status: SessionRow['status'] }) {
  if (status === 'live') {
    return (
      <span className="inline-flex items-center gap-1.5 text-xs font-medium">
        <LiveDot />
        Live
      </span>
    )
  }
  if (status === 'aborted') {
    return (
      <span className="inline-flex items-center gap-1.5 text-xs font-medium">
        <StatusIcon severity="warning" className="size-3.5" />
        Aborted
      </span>
    )
  }
  return <span className="text-xs text-muted-foreground">Complete</span>
}
