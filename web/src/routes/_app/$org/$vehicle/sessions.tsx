import { createFileRoute } from '@tanstack/react-router'
import { Upload } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { FilterMenu, SearchInput } from '@/components/app/filters'
import { PageHeader } from '@/components/app/page-header'
import { Heatmap } from '@/components/charts/heatmap'
import { SessionStatus } from '@/components/dashboard/status'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useCurrentVehicle, useTelemetry } from '@/hooks/use-vehicle'
import { cn } from '@/lib/utils'
import {
  activityDate,
  activityDays,
  activityFor,
  activityWeeks,
  sessionTypes,
  sessionsFor,
  type SessionType,
} from '@/mocks/sessions'

export const Route = createFileRoute('/_app/$org/$vehicle/sessions')({
  component: Sessions,
})

const weekdays = ['Mon', '', 'Wed', '', 'Fri', '', 'Sun']

function Sessions() {
  const vehicle = useCurrentVehicle()
  const telemetry = useTelemetry(vehicle)
  const sessions = sessionsFor(vehicle.slug)
  const activity = activityFor(vehicle.slug)
  const [query, setQuery] = useState('')
  const [type, setType] = useState<SessionType | null>(null)
  const [driver, setDriver] = useState<string | null>(null)

  const drivers = [...new Set(sessions.map((s) => s.driver))].sort()
  const filtered = sessions.filter(
    (s) =>
      (!type || s.type === type) &&
      (!driver || s.driver === driver) &&
      `${s.name} ${s.location}`.toLowerCase().includes(query.toLowerCase()),
  )
  const runDays = activity.filter((v) => v > 0).length
  const driveHours = ((telemetry?.laps ?? 0) * 80) / 3600

  return (
    <>
      <PageHeader title="Sessions" scope="vehicle">
        <Button variant="outline" size="sm">
          <Upload />
          Import log
        </Button>
      </PageHeader>

      <div className="space-y-4 p-4 md:p-6">
        <div className="grid gap-4 xl:grid-cols-12">
          <Panel title="All time" className="xl:col-span-4">
            <StatGrid className="grid-cols-2">
              <Stat label="Sessions" value={String(telemetry?.sessions ?? 0)} size="lg" />
              <Stat label="Laps" value={(telemetry?.laps ?? 0).toLocaleString()} size="lg" />
              <Stat label="Distance" value={(telemetry?.distance ?? 0).toLocaleString()} unit="mi" size="lg" />
              <Stat label="Drive time" value={driveHours.toFixed(1)} unit="h" size="lg" />
              <Stat label="Run days" value={String(runDays)} hint="last 26 weeks" size="lg" />
              <Stat label="Data" value={((telemetry?.sessions ?? 0) * 8.6).toFixed(0)} unit="GB" size="lg" />
            </StatGrid>
          </Panel>

          <Panel title="Track time" channel="Laps per day" meta="Last 26 weeks" className="xl:col-span-8">
            <Heatmap
              values={activity}
              rows={activityDays}
              columns={activityWeeks}
              domain={[0, 60]}
              emptyAtMin
              cellClassName="h-[22px]"
              rowLabelClassName="leading-[22px]"
              rowLabel={(row) => weekdays[row]}
              cellLabel={(row, column) => activityDate(row, column)}
              format={(v) => `${Math.round(v)} laps`}
            />
          </Panel>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <SearchInput
            placeholder="Search sessions"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="w-full sm:w-64"
          />
          <FilterMenu label="Type" value={type} options={sessionTypes} onChange={setType} />
          <FilterMenu label="Driver" value={driver} options={drivers} onChange={setDriver} />
        </div>

        <Panel title="All sessions" meta={`${filtered.length} of ${sessions.length}`} bodyClassName="px-0 pb-0">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Session</TableHead>
                <TableHead>Type</TableHead>
                <TableHead>Driver</TableHead>
                <TableHead className="text-right">Laps</TableHead>
                <TableHead className="text-right">Best lap</TableHead>
                <TableHead className="text-right">Duration</TableHead>
                <TableHead className="text-right">Distance</TableHead>
                <TableHead className="text-right">Data</TableHead>
                <TableHead>Status</TableHead>
                <TableHead>Date</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map((s) => (
                <TableRow key={s.id} className="cursor-pointer">
                  <TableCell>
                    <div className="font-medium">{s.name}</div>
                    <div className="text-xs text-muted-foreground">{s.location}</div>
                  </TableCell>
                  <TableCell>
                    <Badge variant="outline">{s.type}</Badge>
                  </TableCell>
                  <TableCell className="text-muted-foreground">{s.driver}</TableCell>
                  <Num>{s.laps}</Num>
                  <Num>{s.best}</Num>
                  <Num>{s.duration}</Num>
                  <Num>
                    {s.distance.toFixed(1)} <Unit>mi</Unit>
                  </Num>
                  <Num>
                    {s.size.toFixed(1)} <Unit>GB</Unit>
                  </Num>
                  <TableCell>
                    <SessionStatus status={s.status} />
                  </TableCell>
                  <TableCell className="text-muted-foreground">{s.date}</TableCell>
                </TableRow>
              ))}
              {filtered.length === 0 && (
                <TableRow>
                  <TableCell colSpan={10} className="py-10 text-center text-muted-foreground">
                    No sessions match these filters.
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </Panel>
      </div>
    </>
  )
}

function Num({ children, className }: { children: ReactNode; className?: string }) {
  return <TableCell className={cn('text-right font-mono tabular-nums', className)}>{children}</TableCell>
}

function Unit({ children }: { children: ReactNode }) {
  return <span className="text-[10px] text-muted-foreground">{children}</span>
}
