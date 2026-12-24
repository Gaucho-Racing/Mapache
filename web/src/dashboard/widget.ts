import type { ComponentType } from 'react'
import type { Query, QueryResults } from './query'
import type { Intent, ViewState } from './view'

// Plain JSON Schema: it drives the settings form and can be checked by the
// server without running widget code.
export type JSONSchema = {
  type?: 'object' | 'array' | 'string' | 'number' | 'integer' | 'boolean'
  properties?: Record<string, JSONSchema>
  items?: JSONSchema
  required?: string[]
  default?: unknown
  enum?: unknown[]
  minimum?: number
  maximum?: number
  minItems?: number
  format?: string
  title?: string
  description?: string
}

export type WatchKey = 'spans' | 'domain' | 'view' | 'selection'

export type Size = { width: number; height: number }

export type WidgetProps<P> = {
  view: ViewState
  params: P
  data: QueryResults
  size: Size
  emit: (intent: Intent) => void
}

// A widget talks only to the view context: it reads it, sends intents to
// change it, and declares data instead of fetching. Cursor and playhead
// drawing goes through useFrame inside the component, never through state.
export type WidgetDefinition<P = Record<string, unknown>> = {
  id: string
  version: string
  name: string
  params: JSONSchema
  // The slow-state slices whose changes re-run data and render. A widget that
  // watches nothing would never update, so at least one is required.
  watch: readonly [WatchKey, ...WatchKey[]]
  data: (view: ViewState, params: P, size: Size) => Query[]
  Component: ComponentType<WidgetProps<P>>
}

const ID = /^(gr|team|me)\.[a-z0-9-]+(\.[a-z0-9-]+)*$/
const SEMVER = /^\d+\.\d+\.\d+$/

export function defineWidget<P>(definition: WidgetDefinition<P>): WidgetDefinition<P> {
  if (!ID.test(definition.id)) throw new Error(`widget id ${definition.id} must look like gr.name`)
  if (!SEMVER.test(definition.version)) throw new Error(`widget ${definition.id} needs a semver version`)
  return definition
}

// Params differ per widget, so a registry holds them untyped.
export type AnyWidget = WidgetDefinition<any>

export type WidgetRegistry = ReadonlyMap<string, AnyWidget>

export function createRegistry(definitions: AnyWidget[]): WidgetRegistry {
  const registry = new Map<string, AnyWidget>()
  for (const d of definitions) {
    const use = `${d.id}@${d.version}`
    if (registry.has(use)) throw new Error(`widget ${use} is registered twice`)
    registry.set(use, d)
  }
  return registry
}
