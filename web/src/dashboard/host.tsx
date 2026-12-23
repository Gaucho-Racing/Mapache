import { Component, type CSSProperties, type ReactNode } from 'react'
import { useWidth } from '@/components/charts/scale'
import { Panel } from '@/components/hud/panel'
import { GRID_COLUMNS, type DashboardDocument, type WidgetPlacement } from './doc'
import { QuerySourceContext, useQueryResults, type QuerySource } from './query'
import { ViewStoreContext, useView, useViewStore, type ViewStore } from './store'
import type { AnyWidget, WatchKey, WidgetRegistry } from './widget'
import type { ViewState } from './view'

const ROW_HEIGHT = 64
const GAP = 16

type RuntimeProps = { store: ViewStore; source: QuerySource; children: ReactNode }

export function DashboardRuntime({ store, source, children }: RuntimeProps) {
  return (
    <ViewStoreContext value={store}>
      <QuerySourceContext value={source}>{children}</QuerySourceContext>
    </ViewStoreContext>
  )
}

type GridProps = { document: DashboardDocument; registry: WidgetRegistry; vehicleID: string }

export function DashboardGrid({ document, registry, vehicleID }: GridProps) {
  return (
    <div
      className="grid grid-cols-1 xl:grid-cols-(--cols)"
      style={
        { '--cols': `repeat(${GRID_COLUMNS}, minmax(0, 1fr))`, gridAutoRows: ROW_HEIGHT, gap: GAP } as CSSProperties
      }
    >
      {document.widgets.map((placement) => (
        <div
          key={placement.key}
          className="row-(--span) min-w-0 xl:col-(--col) xl:row-(--row)"
          style={
            {
              '--col': `${placement.at.x + 1} / span ${placement.at.w}`,
              '--row': `${placement.at.y + 1} / span ${placement.at.h}`,
              '--span': `span ${placement.at.h}`,
            } as CSSProperties
          }
        >
          <WidgetBoundary key={placement.use} placement={placement}>
            <WidgetSlot placement={placement} widget={registry.get(placement.use)} vehicleID={vehicleID} />
          </WidgetBoundary>
        </div>
      ))}
    </div>
  )
}

function WidgetSlot({
  placement,
  widget,
  vehicleID,
}: {
  placement: WidgetPlacement
  widget?: AnyWidget
  vehicleID: string
}) {
  if (!widget) {
    return (
      <Unavailable title="Unavailable widget">
        This dashboard uses {placement.use}, which this version of Mapache does not include.
      </Unavailable>
    )
  }
  return <WidgetHost placement={placement} widget={widget} vehicleID={vehicleID} />
}

const pick = (state: ViewState, watch: readonly WatchKey[]) => watch.map((k) => state[k])
const sameSlices = (a: unknown[], b: unknown[]) => a.length === b.length && a.every((v, i) => v === b[i])

// The widget re-renders only when a watched slice, its params, its data or
// its size change; cursor moves reach it through useFrame instead.
function WidgetHost({
  placement,
  widget,
  vehicleID,
}: {
  placement: WidgetPlacement
  widget: AnyWidget
  vehicleID: string
}) {
  const store = useViewStore()
  useView((s) => pick(s, widget.watch), sameSlices)
  const view = store.getState()
  const [ref, width] = useWidth<HTMLDivElement>()
  const size = { width, height: placement.at.h * ROW_HEIGHT + (placement.at.h - 1) * GAP }
  const data = useQueryResults(vehicleID, width > 0 ? widget.data(view, placement.params, size) : [])
  const Widget = widget.Component
  return (
    <div ref={ref} className="h-full">
      {width > 0 && <Widget view={view} params={placement.params} data={data} size={size} emit={store.dispatch} />}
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

type BoundaryProps = { placement: WidgetPlacement; children: ReactNode }

class WidgetBoundary extends Component<BoundaryProps, { failed: boolean }> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  render() {
    if (this.state.failed) {
      return (
        <Unavailable title="Widget error">
          {this.props.placement.use} stopped working. The rest of the dashboard is unaffected.
        </Unavailable>
      )
    }
    return this.props.children
  }
}
