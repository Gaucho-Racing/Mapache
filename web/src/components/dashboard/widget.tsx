import { Link } from '@tanstack/react-router'
import { Copy, Ellipsis, LoaderCircle, Pencil, SquareArrowOutUpRight, Trash2, TriangleAlert } from 'lucide-react'
import {
  useCallback,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
} from 'react'
import { MapView } from '@/components/dashboard/map-view'
import { VideoWidget } from '@/components/dashboard/video-widget'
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
import { cursorTime, followWindow, useCursorSelector, useCursorStore } from '@/hooks/use-cursor'
import { useWidgetData, type WidgetData } from '@/hooks/use-widget-data'
import { formatNumber } from '@/lib/chart-format'
import { durationToken, type Timeframe } from '@/lib/timeframe'
import { cn } from '@/lib/utils'
import { gridColumns, maxRows, minSize, reduce, reducers, severityOf, type Severity, type Widget } from '@/lib/widgets'

const severityLabels: Record<Severity, string> = {
  good: 'Good',
  warning: 'Warning',
  serious: 'Serious',
  critical: 'Critical',
}

const emptyPlot: Plot = { x: [], series: [], stepMs: 0 }

const queryRanges = new Set(['1m', '5m', '15m', '1h', '6h', '24h', '7d'])

type Size = { width: number; height: number }

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))

function useHeight<T extends HTMLElement>() {
  const ref = useRef<T>(null)
  const [height, setHeight] = useState(0)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const observer = new ResizeObserver(([entry]) => setHeight(Math.floor(entry.contentRect.height)))
    observer.observe(el)
    return () => observer.disconnect()
  }, [])
  return [ref, height] as const
}

export function WidgetCard({
  orgId,
  vehicleId,
  widget,
  tf,
  tz,
  readOnly = false,
  dragging,
  onDragStart,
  onResize,
  onResizing,
  onEdit,
  onDuplicate,
  onDelete,
}: {
  orgId: string
  vehicleId: string
  widget: Widget
  tf: Timeframe
  tz: string
  readOnly?: boolean
  dragging: boolean
  onDragStart: (e: ReactPointerEvent<HTMLElement>) => void
  onResize: (size: Size) => void
  onResizing: (active: boolean) => void
  onEdit: () => void
  onDuplicate: () => void
  onDelete: () => void
}) {
  const [resizing, setResizing] = useState<Size | null>(null)
  const shown = resizing ? { ...widget, ...resizing } : widget
  const data = useWidgetData(orgId, vehicleId, widget, tf)
  const [body, bodyHeight] = useHeight<HTMLDivElement>()
  const range = tf.kind === 'relative' ? durationToken(tf.ms).replace(/^1d$/, '24h') : null

  function startResize(e: ReactPointerEvent<HTMLElement>) {
    if (e.button !== 0) return
    e.preventDefault()
    e.stopPropagation()
    const item = e.currentTarget.parentElement!
    const grid = item.parentElement!
    const style = getComputedStyle(grid)
    const cols = style.gridTemplateColumns.split(' ').length
    const gap = parseFloat(style.columnGap) || 0
    const col = (grid.clientWidth - gap * (cols - 1)) / cols
    const row = parseFloat(style.gridAutoRows) || 56
    const rowGap = parseFloat(style.rowGap) || 0
    const box = item.getBoundingClientRect()
    const start = { x: e.clientX, y: e.clientY, w: box.width, h: box.height }
    const min = minSize(widget)
    let next: Size = { width: widget.width, height: widget.height }
    document.body.style.cursor = 'nwse-resize'
    document.body.classList.add('select-none')
    onResizing(true)

    const move = (ev: PointerEvent) => {
      next = {
        width:
          cols === gridColumns
            ? clamp(Math.round((start.w + ev.clientX - start.x + gap) / (col + gap)), min.width, gridColumns)
            : widget.width,
        height: clamp(Math.round((start.h + ev.clientY - start.y + rowGap) / (row + rowGap)), min.height, maxRows),
      }
      setResizing(next)
    }
    const end = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', end)
      window.removeEventListener('pointercancel', end)
      document.body.style.cursor = ''
      document.body.classList.remove('select-none')
      setResizing(null)
      onResizing(false)
      if (next.width !== widget.width || next.height !== widget.height) onResize(next)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', end)
    window.addEventListener('pointercancel', end)
  }

  const menu =
    readOnly && widget.kind === 'note' ? null : (
      <DropdownMenu>
        <DropdownMenuTrigger
          aria-label={`${widget.title} options`}
          className="flex size-7 items-center justify-center rounded-md text-muted-foreground opacity-0 outline-none group-focus-within/widget:opacity-100 group-hover/widget:opacity-100 hover:bg-muted hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=open]:bg-muted data-[state=open]:opacity-100"
        >
          <Ellipsis className="size-4" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-48">
          {!readOnly && (
            <>
              <DropdownMenuItem onSelect={onEdit}>
                <Pencil />
                Edit
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={onDuplicate}>
                <Copy />
                Duplicate
              </DropdownMenuItem>
            </>
          )}
          {widget.kind !== 'note' && (
            <DropdownMenuItem asChild>
              <Link
                to="/$org/$vehicle/queries"
                from="/$org/$vehicle/dashboards/$dashboard"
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
          {!readOnly && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem variant="destructive" onSelect={onDelete}>
                <Trash2 />
                Delete
              </DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
    )

  return (
    <div
      data-widget={widget.id}
      className={cn(
        'group/widget relative col-span-1 md:[grid-column:span_var(--span)]',
        dragging && 'rounded-xl opacity-50 ring-2 ring-hud',
        resizing && 'rounded-xl ring-2 ring-hud',
      )}
      style={{ '--span': shown.width, gridRow: `span ${shown.height}` } as CSSProperties}
    >
      {shown.height === 1 ? (
        <section
          onPointerDown={readOnly ? undefined : onDragStart}
          className={cn(
            'flex h-full flex-col justify-center overflow-hidden rounded-xl border bg-panel px-3 shadow-xs',
            !readOnly && 'cursor-grab touch-none active:cursor-grabbing',
          )}
        >
          <WithReplay plot={data.plot ?? emptyPlot}>
            {(p) => <CompactBody widget={shown} data={{ ...data, plot: data.plot && p }} />}
          </WithReplay>
          <div className="absolute top-1 right-2.5">{menu}</div>
        </section>
      ) : (
        <Panel
          title={widget.title || 'Untitled'}
          channel={widget.kind === 'timeseries' || widget.kind === 'map' ? widget.unit : undefined}
          className="h-full"
          bodyClassName="relative min-h-0"
          headerProps={
            readOnly
              ? undefined
              : { onPointerDown: onDragStart, className: 'cursor-grab active:cursor-grabbing touch-none' }
          }
          meta={
            data.live && data.live !== 'live' ? (
              <LiveBadge status={data.live} />
            ) : data.loading ? (
              <LoaderCircle className="size-3.5 animate-spin" aria-label="Loading" />
            ) : undefined
          }
        >
          <div ref={body} className="absolute inset-x-4 top-0 bottom-4">
            {bodyHeight > 0 && (
              <WidgetBody widget={shown} data={data} scope={{ orgId, vehicleId, tf }} tz={tz} height={bodyHeight} />
            )}
          </div>
        </Panel>
      )}
      {shown.height > 1 && menu && <div className="absolute top-2 right-2.5 rounded-md bg-panel">{menu}</div>}
      {!readOnly && (
        <span
          role="separator"
          aria-label={`Resize ${widget.title}`}
          onPointerDown={startResize}
          className={cn(
            'absolute right-0 bottom-0 flex size-5 cursor-nwse-resize touch-none items-end justify-end p-1 text-subtle-foreground opacity-0 transition-opacity group-hover/widget:opacity-100 hover:text-foreground',
            resizing && 'opacity-100',
          )}
        >
          <svg viewBox="0 0 8 8" className="size-2.5" aria-hidden>
            <path d="M7 1 1 7M7 4 4 7" stroke="currentColor" strokeWidth="1.25" strokeLinecap="round" />
          </svg>
        </span>
      )}
    </div>
  )
}

function formatterFor(widget: Widget) {
  const decimals = widget.decimals
  return (v: number) =>
    !Number.isFinite(v)
      ? '–'
      : decimals === undefined
        ? formatNumber(v)
        : v.toLocaleString(undefined, { minimumFractionDigits: decimals, maximumFractionDigits: decimals })
}

function CompactBody({ widget, data }: { widget: Widget; data: WidgetData }) {
  const title = <p className="truncate pr-6 text-xs text-muted-foreground">{widget.title || 'Untitled'}</p>
  if (widget.kind === 'note') {
    return <p className="truncate text-sm">{widget.text || widget.title || 'Empty note.'}</p>
  }
  const series = data.plot?.series[0]
  if (data.problem || !series) {
    return (
      <>
        {title}
        <span className="flex items-center gap-1.5 text-sm text-muted-foreground" title={data.problem?.message}>
          {data.problem ? <TriangleAlert className="size-3.5 text-status-critical" /> : null}
          {data.problem ? 'Query failed' : data.loading ? 'Loading…' : '–'}
        </span>
      </>
    )
  }
  const v = reduce(series.values, widget.reducer ?? 'last')
  const mapped = Number.isFinite(v) ? widget.mapping?.[String(Math.round(v))] : undefined
  const severity = severityOf(v, widget.thresholds)
  const unit = widget.units?.[series.name] ?? widget.unit
  return (
    <>
      {title}
      <div className="flex min-w-0 items-center gap-1.5">
        {severity && <StatusIcon severity={severity} className="size-3.5" />}
        <span className="truncate font-display text-lg leading-6 font-semibold tabular-nums">
          {mapped ?? formatterFor(widget)(v)}
        </span>
        {!mapped && unit && <span className="shrink-0 text-xs text-muted-foreground">{unit}</span>}
        {severity && !mapped && <span className="sr-only">{severityLabels[severity]}</span>}
      </div>
    </>
  )
}

export type WidgetScope = { orgId: string; vehicleId: string; tf: Timeframe }

export function WidgetBody({
  widget,
  data,
  scope,
  tz,
  height,
}: {
  widget: Widget
  data: WidgetData
  scope: WidgetScope
  tz: string
  height: number
}) {
  const format = formatterFor(widget)

  if (widget.kind === 'video') {
    return <VideoWidget orgId={scope.orgId} vehicleId={scope.vehicleId} tf={scope.tf} tz={tz} height={height} />
  }

  if (widget.kind === 'note') {
    return (
      <div className="overflow-auto text-sm whitespace-pre-wrap text-muted-foreground" style={{ height }}>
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
        <WithCursor plot={plot}>
          {(p, cursor) => (
            <Charts
              plot={p}
              timeZone={tz === 'local' ? undefined : tz}
              height={height}
              fit
              formatValue={(v) => `${format(v)}${widget.unit ? ` ${widget.unit}` : ''}`}
              {...cursor}
            />
          )}
        </WithCursor>
      )
    case 'map':
      return (
        <WithCursor plot={plot} map>
          {(p, cursor) => (
            <MapView
              plot={p}
              mapStyle={widget.mapStyle}
              height={Math.max(60, height - 24)}
              unit={widget.unit}
              tz={tz}
              format={format}
              {...cursor}
            />
          )}
        </WithCursor>
      )
    case 'value':
      return (
        <WithReplay plot={plot}>
          {(p) => <Values plot={p} widget={widget} height={height} format={format} unitFor={unitFor} />}
        </WithReplay>
      )
    case 'bars':
      return (
        <WithReplay plot={plot}>
          {(p) => <Bars plot={p} widget={widget} height={height} format={format} unitFor={unitFor} />}
        </WithReplay>
      )
    case 'table':
      return (
        <div className="overflow-auto" style={{ height }}>
          <WithReplay plot={plot}>
            {(p) => <Summary plot={p} widget={widget} format={format} unitFor={unitFor} />}
          </WithReplay>
        </div>
      )
  }
}

type CursorProps = {
  cursor?: number | null
  onCursor?: (ms: number | null) => void
  window?: [number, number] | null
  now?: number | null
}

type CursorView = { hover: number | null; now: number | null; window: [number, number] | null }

const sameView = (a: CursorView, b: CursorView) =>
  a.hover === b.hover && a.now === b.now && a.window?.[0] === b.window?.[0] && a.window?.[1] === b.window?.[1]

// WithCursor shares the hover cursor between widgets. While following a
// replay, charts show the follow window around the playhead with what comes
// after it dimmed, and the map zooms to the stretch driven inside the window.
// Charts that aren't following ignore the playhead, so a replay doesn't
// re-render them every frame.
function WithCursor({
  plot,
  map,
  children,
}: {
  plot: Plot
  map?: boolean
  children: (plot: Plot, cursor: CursorProps) => ReactNode
}) {
  const store = useCursorStore()
  const view = useCursorSelector((s): CursorView => {
    const window = followWindow(s)
    const now = map || window ? s.playhead : null
    return { hover: cursorTime(s), now, window: window && map ? [window[0], s.playhead!] : window }
  }, sameView)
  const onCursor = useCallback((ms: number | null) => store?.set({ hover: ms }), [store])
  if (!store) return children(plot, {})
  return children(plot, { cursor: view.hover, onCursor, now: view.now, window: view.window })
}

// WithReplay treats the playhead as the present: summaries only see readings
// up to it, and from the start of the follow window when one is set. It only
// re-renders when the playhead crosses into another bucket.
function WithReplay({ plot, children }: { plot: Plot; children: (plot: Plot) => ReactNode }) {
  const cut = useCursorSelector((s) => {
    if (s.playhead === null) return ''
    const window = followWindow(s)
    return cutOf(plot, s.playhead, window ? window[0] : -Infinity)
  })
  const shown = useMemo(() => {
    if (!cut) return plot
    const [lo, hi] = cut.split(':').map(Number)
    return {
      ...plot,
      x: plot.x.slice(lo, hi),
      series: plot.series.map((s) => ({ ...s, values: s.values.slice(lo, hi) })),
    }
  }, [plot, cut])
  return children(shown)
}

function cutOf(plot: Plot, at: number, start: number) {
  const xs = plot.x
  let lo = 0
  while (lo < xs.length && xs[lo] + plot.stepMs <= start) lo++
  let hi = xs.length
  while (hi > lo && xs[hi - 1] > at) hi--
  return `${lo}:${hi}`
}

function Centered({ height, children }: { height: number; children: ReactNode }) {
  return (
    <div
      className="flex items-center justify-center gap-2 px-4 text-center text-sm text-muted-foreground"
      style={{ height }}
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
  const tight = height < 90
  return (
    <div
      className={cn('grid h-full', !single && 'gap-px overflow-hidden rounded-lg border bg-border')}
      style={{
        height,
        gridTemplateColumns: `repeat(${Math.min(plot.series.length, 4)}, minmax(0, 1fr))`,
      }}
    >
      {plot.series.map((s) => {
        const v = reduce(s.values, reducer)
        const mapped = Number.isFinite(v) ? widget.mapping?.[String(Math.round(v))] : undefined
        const severity = severityOf(v, widget.thresholds)
        const unit = unitFor(s.name)
        return (
          <div
            key={s.name}
            className={cn(
              'flex flex-col justify-center bg-panel',
              tight ? 'gap-0.5' : 'gap-2',
              !single && (tight ? 'px-3 py-1.5' : 'px-4 py-3'),
            )}
          >
            <div className="flex min-w-0 items-center gap-2">
              {mapped && severity && <StatusIcon severity={severity} className="size-6 shrink-0" />}
              <span
                className={cn(
                  'truncate font-display font-semibold tabular-nums',
                  single && height >= 110 ? 'text-5xl' : tight ? 'text-2xl' : 'text-3xl',
                )}
              >
                {mapped ?? format(v)}
              </span>
              {!mapped && unit && <span className="self-end pb-1 text-sm text-muted-foreground">{unit}</span>}
            </div>
            <div className="flex min-w-0 items-center gap-3 text-xs text-muted-foreground">
              <span className="min-h-4 truncate">
                {captionOf(single && s.label === widget.title ? null : s.label, reducer)}
              </span>
              {severity && !mapped && (
                <span className="flex shrink-0 items-center gap-1.5 font-medium text-foreground">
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
  const name = reducers.find((r) => r.value === reducer)?.label.toLowerCase()
  const parts = [label, reducer === 'last' || label?.toLowerCase() === name ? null : name]
  const text = parts.filter(Boolean).join(' · ')
  return text.charAt(0).toUpperCase() + text.slice(1)
}

function Bars({ plot, widget, height, format, unitFor }: ViewProps) {
  const reducer = widget.reducer ?? 'avg'
  const rows = plot.series.map((s) => ({ ...s, v: reduce(s.values, reducer) }))
  const top = widget.unit === '%' ? 100 : Math.max(0, ...rows.map((r) => (Number.isFinite(r.v) ? r.v : 0)))
  return (
    <div className="flex flex-col justify-center gap-3 overflow-y-auto" style={{ height }}>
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
