import { GripHorizontal, Settings2, Trash2 } from 'lucide-react'
import {
  Component,
  memo,
  useLayoutEffect,
  useMemo,
  useRef,
  type CSSProperties,
  type KeyboardEvent,
  type PointerEvent,
  type ReactNode,
} from 'react'
import { useWidth } from '@/components/charts/scale'
import { Panel } from '@/components/hud/panel'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { GRID_COLUMNS, MAX_HEIGHT, type DashboardDocument, type GridRect, type WidgetPlacement } from './doc'
import { clampRect, MIN_SPAN, settle } from './layout'
import { QueryPlanner } from './planner'
import { FRESH_MS, PlannerProvider, useQueryResults, type QuerySource } from './query'
import { RuntimeContext, useRuntime } from './runtime'
import { useView, useViewStore, ViewStoreContext, type ViewStore } from './store'
import type { ViewState } from './view'
import { checkParams, type AnyWidget, type WatchKey, type WidgetRegistry } from './widget'

const ROW_HEIGHT = 64
const GAP = 16

type RuntimeProps = {
  store: ViewStore
  source: QuerySource
  registry: WidgetRegistry
  vehicleID: string
  children: ReactNode
}

export function DashboardRuntime({ store, source, registry, vehicleID, children }: RuntimeProps) {
  const planner = useMemo(() => new QueryPlanner(source, FRESH_MS), [source])
  const runtime = useMemo(() => ({ registry, vehicleID }), [registry, vehicleID])
  return (
    <RuntimeContext value={runtime}>
      <ViewStoreContext value={store}>
        <PlannerProvider value={planner}>{children}</PlannerProvider>
      </ViewStoreContext>
    </RuntimeContext>
  )
}

type GridProps = {
  document: DashboardDocument
  // Set while editing; the grid is read-only without it.
  onChange?: (document: DashboardDocument) => void
  onSettings?: (key: string) => void
}

type DragMode = 'move' | 'resize'
type Drag = { key: string; mode: DragMode; x: number; y: number; from: WidgetPlacement[]; step: string }

const DIRECTIONS: Record<string, [number, number]> = {
  ArrowLeft: [-1, 0],
  ArrowRight: [1, 0],
  ArrowUp: [0, -1],
  ArrowDown: [0, 1],
}

function change(widgets: WidgetPlacement[], key: string, mode: DragMode, dx: number, dy: number) {
  const apply = (at: GridRect) =>
    mode === 'move'
      ? clampRect({ ...at, x: at.x + dx, y: at.y + dy })
      : {
          ...at,
          w: Math.min(Math.max(at.w + dx, MIN_SPAN), GRID_COLUMNS - at.x),
          h: Math.min(Math.max(at.h + dy, MIN_SPAN), MAX_HEIGHT),
        }
  return settle(
    widgets.map((w) => (w.key === key ? { ...w, at: apply(w.at) } : w)),
    key,
  )
}

export function DashboardGrid({ document, onChange, onSettings }: GridProps) {
  const editing = onChange !== undefined
  const root = useRef<HTMLDivElement>(null)
  const drag = useRef<Drag | null>(null)
  const latest = useRef({ document, onChange, onSettings })
  useLayoutEffect(() => {
    latest.current = { document, onChange, onSettings }
  })

  // One stable object, so widgets that did not move skip rendering during a drag.
  const edit = useMemo<Edit>(() => {
    const commit = (widgets: WidgetPlacement[]) => latest.current.onChange?.({ ...latest.current.document, widgets })
    return {
      start: (e, key, mode) => {
        if (e.button !== 0) return
        e.preventDefault()
        e.currentTarget.focus()
        e.currentTarget.setPointerCapture(e.pointerId)
        drag.current = { key, mode, x: e.clientX, y: e.clientY, from: latest.current.document.widgets, step: '0,0' }
      },
      move: (e) => {
        const d = drag.current
        if (!d || !root.current) return
        const dx = Math.round((e.clientX - d.x) / ((root.current.clientWidth + GAP) / GRID_COLUMNS))
        const dy = Math.round((e.clientY - d.y) / (ROW_HEIGHT + GAP))
        const step = `${dx},${dy}`
        if (step === d.step) return
        d.step = step
        commit(change(d.from, d.key, d.mode, dx, dy))
      },
      end: (e) => {
        if (e.type === 'pointercancel' && drag.current) commit(drag.current.from)
        drag.current = null
      },
      key: (e, key) => {
        const direction = DIRECTIONS[e.key]
        if (!direction) return
        e.preventDefault()
        e.stopPropagation()
        commit(change(latest.current.document.widgets, key, e.shiftKey ? 'resize' : 'move', ...direction))
      },
      settings: (key) => latest.current.onSettings?.(key),
      remove: (key) => commit(settle(latest.current.document.widgets.filter((w) => w.key !== key))),
    }
  }, [])

  // Reading order, for the single column on narrow screens and for the keyboard.
  // Not while editing: moving a widget in the page would end its own drag.
  const widgets = editing ? document.widgets : [...document.widgets].sort((a, b) => a.at.y - b.at.y || a.at.x - b.at.x)

  return (
    <div className={cn(editing && 'overflow-x-auto pb-2')}>
      <div
        ref={root}
        className={cn('grid', editing ? 'min-w-[60rem] grid-cols-(--cols)' : 'grid-cols-1 xl:grid-cols-(--cols)')}
        style={
          { '--cols': `repeat(${GRID_COLUMNS}, minmax(0, 1fr))`, gridAutoRows: ROW_HEIGHT, gap: GAP } as CSSProperties
        }
      >
        {widgets.map((placement) => (
          <Cell key={placement.key} placement={placement} edit={editing ? edit : undefined} />
        ))}
      </div>
    </div>
  )
}

type Edit = {
  start: (e: PointerEvent<HTMLElement>, key: string, mode: DragMode) => void
  move: (e: PointerEvent) => void
  end: (e: PointerEvent) => void
  key: (e: KeyboardEvent, key: string) => void
  settings: (key: string) => void
  remove: (key: string) => void
}

const Cell = memo(function Cell({ placement, edit }: { placement: WidgetPlacement; edit?: Edit }) {
  const { registry } = useRuntime()
  const { key, use, params, at } = placement
  const name = registry.get(use)?.name ?? use
  const drag = (mode: DragMode) =>
    edit && {
      onPointerDown: (e: PointerEvent<HTMLElement>) => edit.start(e, key, mode),
      onPointerMove: edit.move,
      onPointerUp: edit.end,
      onPointerCancel: edit.end,
    }
  return (
    <div
      data-widget={key}
      className={cn(
        'relative min-w-0',
        edit ? 'col-(--col) row-(--row)' : 'row-(--span) xl:col-(--col) xl:row-(--row)',
      )}
      style={
        {
          '--col': `${at.x + 1} / span ${at.w}`,
          '--row': `${at.y + 1} / span ${at.h}`,
          '--span': `span ${at.h}`,
        } as CSSProperties
      }
    >
      <WidgetBoundary key={`${use}${JSON.stringify(params)}`} use={use}>
        <WidgetHost use={use} params={params} height={at.h * ROW_HEIGHT + (at.h - 1) * GAP} />
      </WidgetBoundary>
      {edit && (
        <>
          <button
            type="button"
            {...drag('move')}
            onKeyDown={(e) => edit.key(e, key)}
            aria-label={`Move ${name}. Arrow keys move it, Shift and arrow keys resize it.`}
            className="absolute inset-x-0 top-0 flex h-11 cursor-grab touch-none items-center justify-center rounded-t-xl border border-dashed border-border-strong outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 active:cursor-grabbing"
          >
            <GripHorizontal className="size-4 text-muted-foreground" />
          </button>
          <div className="absolute top-2 right-2 flex gap-1 rounded-md bg-panel">
            <Button
              variant="outline"
              size="icon-xs"
              aria-label={`Settings for ${name}`}
              onClick={() => edit.settings(key)}
            >
              <Settings2 />
            </Button>
            <Button variant="outline" size="icon-xs" aria-label={`Remove ${name}`} onClick={() => edit.remove(key)}>
              <Trash2 />
            </Button>
          </div>
          <span
            {...drag('resize')}
            data-resize
            aria-hidden
            className="absolute right-0 bottom-0 size-6 cursor-nwse-resize touch-none rounded-br-xl border-r-2 border-b-2 border-hud"
          />
        </>
      )}
    </div>
  )
})

type HostProps = { use: string; params: Record<string, unknown>; height: number }

export function WidgetHost({ use, params, height }: HostProps) {
  const { registry } = useRuntime()
  const widget = registry.get(use)
  const problem = useMemo(() => (widget ? checkParams(widget.params, params) : null), [widget, params])
  if (!widget) {
    return (
      <Unavailable title="Unavailable widget">
        This dashboard uses {use}, which this version of Mapache does not include.
      </Unavailable>
    )
  }
  if (problem) {
    return <Unavailable title={widget.name}>These settings do not work: {problem}.</Unavailable>
  }
  return <LoadedWidget widget={widget} params={params} height={height} />
}

const pick = (state: ViewState, watch: readonly WatchKey[]) => watch.map((k) => state[k])
const sameSlices = (a: unknown[], b: unknown[]) => a.length === b.length && a.every((v, i) => v === b[i])

// The widget re-renders only when a watched slice, its params, its data or
// its size change; cursor moves reach it through useFrame instead.
function LoadedWidget({ widget, params, height }: Omit<HostProps, 'use'> & { widget: AnyWidget }) {
  const { vehicleID } = useRuntime()
  const store = useViewStore()
  useView((s) => pick(s, widget.watch), sameSlices)
  const view = store.getState()
  const [ref, width] = useWidth<HTMLDivElement>()
  const size = useMemo(() => ({ width, height }), [width, height])
  const data = useQueryResults(vehicleID, width > 0 ? widget.data(view, params, size) : [])
  const Widget = widget.Component
  return (
    <div ref={ref} style={{ height }}>
      {width > 0 && <Widget view={view} params={params} data={data} size={size} emit={store.dispatch} />}
    </div>
  )
}

function Unavailable({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Panel title={title} className="h-full">
      <p className="text-sm text-muted-foreground">{children}</p>
    </Panel>
  )
}

type BoundaryProps = { use: string; children: ReactNode }

class WidgetBoundary extends Component<BoundaryProps, { failed: boolean }> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  render() {
    if (this.state.failed) {
      return (
        <Unavailable title="Widget error">
          {this.props.use} stopped working. The rest of the dashboard is unaffected.
        </Unavailable>
      )
    }
    return this.props.children
  }
}
