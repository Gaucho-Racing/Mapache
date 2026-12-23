import type { DashboardDocument } from '../doc'
import type { Query } from '../query'
import { convertX } from '../view'
import { createRegistry, defineWidget, type WidgetDefinition } from '../widget'
import { CellTemperatures, DriverCluster, Energy, EventLog, LapTimes, RecentSessions, Track } from './panels'
import { Telemetry, type TelemetryParams } from './telemetry'

const NO_PARAMS = { type: 'object', properties: {} } as const

const panel = (id: string, name: string, Component: WidgetDefinition<Record<string, never>>['Component']) =>
  defineWidget<Record<string, never>>({
    id,
    version: '1.0.0',
    name,
    params: NO_PARAMS,
    watch: ['spans'],
    data: () => [],
    Component,
  })

const telemetry = defineWidget<TelemetryParams>({
  id: 'gr.telemetry',
  version: '1.0.0',
  name: 'Telemetry',
  params: {
    type: 'object',
    required: ['charts'],
    properties: {
      title: { type: 'string' },
      charts: {
        type: 'array',
        minItems: 1,
        items: {
          type: 'object',
          required: ['label', 'unit', 'min', 'max', 'signals'],
          properties: {
            label: { type: 'string' },
            unit: { type: 'string' },
            min: { type: 'number' },
            max: { type: 'number' },
            decimals: { type: 'integer', minimum: 0 },
            height: { type: 'integer', minimum: 60 },
            signals: {
              type: 'array',
              minItems: 1,
              items: {
                type: 'object',
                required: ['name', 'label'],
                properties: { name: { type: 'string' }, label: { type: 'string' } },
              },
            },
          },
        },
      },
    },
  },
  watch: ['spans', 'domain', 'view'],
  data: (view, params, size): Query[] => [
    {
      kind: 'series',
      names: params.charts.flatMap((c) => c.signals.map((s) => s.name)),
      from: convertX(view.spans, view.domain, 'time', view.view[0]),
      to: convertX(view.spans, view.domain, 'time', view.view[1]),
      points: size.width,
    },
  ],
  Component: Telemetry,
})

export const registry = createRegistry([
  panel('gr.driver-cluster', 'Driver cluster', DriverCluster),
  panel('gr.track', 'Track', Track),
  panel('gr.energy', 'Energy', Energy),
  telemetry,
  panel('gr.event-log', 'Event log', EventLog),
  panel('gr.cell-temperatures', 'Cell temperatures', CellTemperatures),
  panel('gr.lap-times', 'Lap times', LapTimes),
  panel('gr.recent-sessions', 'Recent sessions', RecentSessions),
])

// What a vehicle dashboard shows before anyone saves one.
export const defaultDocument: DashboardDocument = {
  widgets: [
    { key: 'cluster', use: 'gr.driver-cluster@1.0.0', params: {}, at: { x: 0, y: 0, w: 5, h: 6 } },
    { key: 'track', use: 'gr.track@1.0.0', params: {}, at: { x: 5, y: 0, w: 4, h: 6 } },
    { key: 'energy', use: 'gr.energy@1.0.0', params: {}, at: { x: 9, y: 0, w: 3, h: 6 } },
    {
      key: 'telemetry',
      use: 'gr.telemetry@1.0.0',
      params: {
        charts: [
          {
            label: 'Speed',
            unit: 'mph',
            min: 0,
            max: 80,
            decimals: 1,
            height: 140,
            signals: [{ name: 'vdm.speed', label: 'Speed' }],
          },
          {
            label: 'Throttle',
            unit: '%',
            min: 0,
            max: 100,
            height: 110,
            signals: [
              { name: 'pedals.apps1', label: 'APPS 1' },
              { name: 'pedals.apps2', label: 'APPS 2' },
            ],
          },
          {
            label: 'Front brake',
            unit: 'bar',
            min: 0,
            max: 60,
            decimals: 1,
            height: 110,
            signals: [{ name: 'pedals.brake_front', label: 'Front brake' }],
          },
        ],
      } satisfies TelemetryParams,
      at: { x: 0, y: 6, w: 8, h: 7 },
    },
    { key: 'events', use: 'gr.event-log@1.0.0', params: {}, at: { x: 8, y: 6, w: 4, h: 7 } },
    { key: 'cells', use: 'gr.cell-temperatures@1.0.0', params: {}, at: { x: 0, y: 13, w: 7, h: 5 } },
    { key: 'laps', use: 'gr.lap-times@1.0.0', params: {}, at: { x: 7, y: 13, w: 5, h: 5 } },
    { key: 'sessions', use: 'gr.recent-sessions@1.0.0', params: {}, at: { x: 0, y: 18, w: 12, h: 4 } },
  ],
}
