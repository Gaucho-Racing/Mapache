import { Link } from '@tanstack/react-router'
import {
  ArrowLeft,
  ArrowRight,
  Copy,
  Ellipsis,
  LoaderCircle,
  Pencil,
  SquareArrowOutUpRight,
  Trash2,
  TriangleAlert,
} from 'lucide-react'
import type { ReactNode } from 'react'
import { RouteMap } from '@/components/dashboard/route-map'
import { StatusIcon } from '@/components/dashboard/status'
import { Panel } from '@/components/hud/panel'
import { Charts, type Plot } from '@/components/query/charts'
import { LiveBadge } from '@/components/query/live-badge'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useWidgetData, type WidgetData } from '@/hooks/use-widget-data'
import { formatNumber } from '@/lib/chart-format'
import { durationToken, type Timeframe } from '@/lib/timeframe'
import { cn } from '@/lib/utils'
import { heights, reduce, reducers, severityOf, type Severity, type Widget } from '@/lib/widgets'

const spans: Record<Widget['width'], string> = {
  3: 'md:col-span-6 xl:col-span-3',
  4: 'md:col-span-6 xl:col-span-4',
  6: 'md:col-span-6',
  8: 'md:col-span-12 xl:col-span-8',
  12: 'md:col-span-12',
}

const severityLabels: Record<Severity, string> = {
  good: 'Good',
  warning: 'Warning',
  serious: 'Serious',
  critical: 'Critical',
}

const queryRanges = new Set(['1m', '5m', '15m', '1h', '6h', '24h', '7d'])

export function WidgetCard({
  orgId,
  vehicleId,
  widget,
  tf,
  tz,
  first,
  last,
  onEdit,
  onDuplicate,
  onMove,
  onDelete,
}: {
  orgId: string
  vehicleId: string
  widget: Widget
  tf: Timeframe
  tz: string
  first: boolean
  last: boolean
  onEdit: () => void
  onDuplicate: () => void
  onMove: (direction: -1 | 1) => void
  onDelete: () => void
}) {
  const data = useWidgetData(orgId, vehicleId, widget, tf)
  const range = tf.kind === 'relative' ? durationToken(tf.ms).replace(/^1d$/, '24h') : null

  return (
    <Panel
      title={widget.title || 'Untitled'}
      channel={widget.kind === 'timeseries' || widget.kind === 'route' ? widget.unit : undefined}
      className={cn('col-span-1', spans[widget.width])}
      meta={
        data.live && data.live !== 'live' ? (
          <LiveBadge status={data.live} />
        ) : data.loading ? (
          <LoaderCircle className="size-3.5 animate-spin" aria-label="Loading" />
        ) : undefined
      }
      actions={
        <DropdownMenu>
          <DropdownMenuTrigger
            aria-label={`${widget.title} options`}
            className="-mr-1.5 flex size-7 items-center justify-center rounded-md text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=open]:bg-muted"
          >
            <Ellipsis className="size-4" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-48">
            <DropdownMenuItem onSelect={onEdit}>
              <Pencil />
              Edit
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={onDuplicate}>
              <Copy />
              Duplicate
            </DropdownMenuItem>
            {widget.kind !== 'note' && (
              <DropdownMenuItem asChild>
                <Link
                  to="/$org/$vehicle/queries"
                  from="/$org/$vehicle/dashboard"
                  search={{
                    queries: widget.queries,
                    ...(range && queryRanges.has(range) ? { range: range as '15m' } : {}),
                  }}
                >
                  <SquareArrowOutUpRight />
                  Open in Queries
                </Link>
              </DropdownMenuItem>
            )}
            <DropdownMenuSeparator />
            <DropdownMenuItem disabled={first} onSelect={() => onMove(-1)}>
              <ArrowLeft />
              Move earlier
            </DropdownMenuItem>
            <DropdownMenuItem disabled={last} onSelect={() => onMove(1)}>
              <ArrowRight />
              Move later
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem variant="destructive" onSelect={onDelete}>
              <Trash2 />
              Delete
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      }
    >
      <WidgetBody widget={widget} data={data} tz={tz} />
    </Panel>
  )
}

export function WidgetBody({ widget, data, tz }: { widget: Widget; data: WidgetData; tz: string }) {
  const height = heights[widget.height]
  const decimals = widget.decimals
  const format = (v: number) =>
    !Number.isFinite(v)
      ? '–'
      : decimals === undefined
        ? formatNumber(v)
        : v.toLocaleString(undefined, { minimumFractionDigits: decimals, maximumFractionDigits: decimals })

  if (widget.kind === 'note') {
    return (
      <div className="overflow-auto text-sm whitespace-pre-wrap text-muted-foreground" style={{ minHeight: height }}>
        {widget.text || 'Empty note.'}
      </div>
    )
  }
  if (data.problem) {
    return (
      <Centered height={height}>
        <TriangleAlert className="size-4 shrink-0 text-status-critical" />
        <span>
          {data.problem.query && <span className="font-mono">{data.problem.query}: </span>}
          {data.problem.message}
        </span>
      </Centered>
    )
  }
  if (!data.plot) {
    return (
      <Centered height={height}>
        {data.loading ? 'Loading…' : widget.queries.length ? 'No readings in this range.' : 'Add a query.'}
      </Centered>
    )
  }

  const plot = data.plot
  const unitFor = (name: string) => widget.units?.[name] ?? widget.unit ?? ''

  switch (widget.kind) {
    case 'timeseries':
      return (
        <Charts
          plot={plot}
          timeZone={tz === 'local' ? undefined : tz}
          height={height}
          formatValue={(v) => `${format(v)}${widget.unit ? ` ${widget.unit}` : ''}`}
        />
      )
    case 'route':
      return <RouteMap plot={plot} height={height} unit={widget.unit} tz={tz} format={format} />
    case 'value':
      return <Values plot={plot} widget={widget} height={height} format={format} unitFor={unitFor} />
    case 'bars':
      return <Bars plot={plot} widget={widget} height={height} format={format} unitFor={unitFor} />
    case 'table':
      return <Summary plot={plot} widget={widget} format={format} unitFor={unitFor} />
  }
}

function Centered({ height, children }: { height: number; children: ReactNode }) {
  return (
    <div
      className="flex items-center justify-center gap-2 px-4 text-center text-sm text-muted-foreground"
      style={{ minHeight: height }}
    >
      {children}
    </div>
  )
}

type ViewProps = {
  plot: Plot
  widget: Widget
  height: number
  format: (v: number) => string
  unitFor: (name: string) => string
}

function Values({ plot, widget, height, format, unitFor }: ViewProps) {
  const reducer = widget.reducer ?? 'last'
  const single = plot.series.length === 1
  return (
    <div
      className={cn('grid h-full', !single && 'gap-px overflow-hidden rounded-lg border bg-border')}
      style={{
        minHeight: height - 16,
        gridTemplateColumns: `repeat(${Math.min(plot.series.length, 4)}, minmax(0, 1fr))`,
      }}
    >
      {plot.series.map((s) => {
        const v = reduce(s.values, reducer)
        const mapped = Number.isFinite(v) ? widget.mapping?.[String(Math.round(v))] : undefined
        const severity = severityOf(v, widget.thresholds)
        const unit = unitFor(s.name)
        return (
          <div key={s.name} className={cn('flex flex-col justify-center gap-2 bg-panel', !single && 'px-4 py-3')}>
            <div className="flex items-center gap-2">
              {mapped && severity && <StatusIcon severity={severity} className="size-6" />}
              <span className={cn('font-display font-semibold tabular-nums', single ? 'text-5xl' : 'text-3xl')}>
                {mapped ?? format(v)}
              </span>
              {!mapped && unit && <span className="self-end pb-1 text-sm text-muted-foreground">{unit}</span>}
            </div>
            <div className="flex items-center gap-3 text-xs text-muted-foreground">
              <span className="min-h-4">{captionOf(single && s.label === widget.title ? null : s.label, reducer)}</span>
              {severity && !mapped && (
                <span className="flex items-center gap-1.5 font-medium text-foreground">
                  <StatusIcon severity={severity} className="size-3.5" />
                  {severityLabels[severity]}
                </span>
              )}
            </div>
          </div>
        )
      })}
    </div>
  )
}

function captionOf(label: string | null, reducer: string) {
  const parts = [label, reducer === 'last' ? null : reducers.find((r) => r.value === reducer)?.label.toLowerCase()]
  const text = parts.filter(Boolean).join(' · ')
  return text.charAt(0).toUpperCase() + text.slice(1)
}

function Bars({ plot, widget, height, format, unitFor }: ViewProps) {
  const reducer = widget.reducer ?? 'avg'
  const rows = plot.series.map((s) => ({ ...s, v: reduce(s.values, reducer) }))
  const top = widget.unit === '%' ? 100 : Math.max(0, ...rows.map((r) => (Number.isFinite(r.v) ? r.v : 0)))
  return (
    <div className="flex flex-col justify-center gap-3" style={{ minHeight: height }}>
      {rows.map((r) => (
        <div key={r.name} className="group grid grid-cols-[minmax(6rem,10rem)_1fr_4.5rem] items-center gap-3 text-sm">
          <span className="truncate text-muted-foreground group-hover:text-foreground">{r.label}</span>
          <span className="h-3 overflow-hidden rounded-sm bg-muted">
            <span
              className="block h-full rounded-r-[4px] bg-series-1 transition-[width] duration-300"
              style={{ width: `${top > 0 && Number.isFinite(r.v) ? Math.max(0, (r.v / top) * 100) : 0}%` }}
            />
          </span>
          <span className="text-right font-mono tabular-nums">
            {format(r.v)}
            {unitFor(r.name) && <span className="text-muted-foreground"> {unitFor(r.name)}</span>}
          </span>
        </div>
      ))}
    </div>
  )
}

function Summary({ plot, widget, format, unitFor }: Omit<ViewProps, 'height'>) {
  const columns = widget.columns?.length ? widget.columns : (['min', 'avg', 'max', 'last'] as const)
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Series</TableHead>
          {columns.map((c) => (
            <TableHead key={c} className="text-right">
              {reducers.find((r) => r.value === c)?.label}
            </TableHead>
          ))}
          <TableHead className="w-12" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {plot.series.map((s) => (
          <TableRow key={s.name}>
            <TableCell className="font-medium">{s.label}</TableCell>
            {columns.map((c) => (
              <TableCell key={c} className="text-right font-mono tabular-nums">
                {format(reduce(s.values, c))}
              </TableCell>
            ))}
            <TableCell className="text-muted-foreground">{unitFor(s.name)}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
