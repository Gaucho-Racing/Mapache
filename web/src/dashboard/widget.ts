import type { ComponentType } from 'react'
import type { DashboardDocument } from './doc'
import type { Query, QueryResults, SignalKind } from './query'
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
  maxItems?: number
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
  summary: string
  params: JSONSchema
  // Settings and grid size a newly added widget starts with.
  defaults: P
  size: { w: number; h: number }
  // The slow-state slices whose changes re-run data and render. A widget that
  // watches nothing would never update, so at least one is required.
  watch: readonly [WatchKey, ...WatchKey[]]
  // Queries that repeat per span come last, so an index keeps its meaning when spans change.
  data: (view: ViewState, params: P, size: Size) => Query[]
  // The kinds of signal this widget can show on its own. Other widgets ask for
  // "a view of this signal" and get the highest score, without naming a widget.
  views?: { kinds: SignalKind[]; score: number; params: (signal: string) => P }[]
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

export function widgetForKind(registry: WidgetRegistry, kind: SignalKind) {
  let best: { use: string; score: number; params: (signal: string) => Record<string, unknown> } | null = null
  for (const [use, widget] of registry) {
    for (const view of widget.views ?? []) {
      if (view.kinds.includes(kind) && view.score > (best?.score ?? -Infinity)) best = { use, ...view }
    }
  }
  return best
}

// checkParams reports the first way a value breaks its schema, or null. It
// covers the JSONSchema type above, not the whole standard.
export function checkParams(schema: JSONSchema, value: unknown, path = 'settings'): string | null {
  const actual = Array.isArray(value) ? 'array' : value === null ? 'null' : typeof value
  if (schema.type === 'integer') {
    if (!Number.isInteger(value)) return `${path} must be a whole number`
  } else if (schema.type && actual !== schema.type)
    return `${path} must be ${/^[aeiou]/.test(schema.type) ? 'an' : 'a'} ${schema.type}`
  if (schema.enum && !schema.enum.includes(value)) return `${path} must be one of ${schema.enum.join(', ')}`
  if (typeof value === 'number') {
    if (!Number.isFinite(value)) return `${path} must be a finite number`
    if (schema.minimum !== undefined && value < schema.minimum) return `${path} must be at least ${schema.minimum}`
    if (schema.maximum !== undefined && value > schema.maximum) return `${path} must be at most ${schema.maximum}`
  }
  if (Array.isArray(value)) {
    if (value.length < (schema.minItems ?? 0))
      return `${path} needs at least ${schema.minItems} item${schema.minItems === 1 ? '' : 's'}`
    if (schema.maxItems !== undefined && value.length > schema.maxItems)
      return `${path} takes at most ${schema.maxItems}`
    for (const [i, item] of value.entries()) {
      const problem = schema.items && checkParams(schema.items, item, `${path}[${i}]`)
      if (problem) return problem
    }
  } else if (actual === 'object') {
    const object = value as Record<string, unknown>
    const missing = schema.required?.find((k) => object[k] === undefined)
    if (missing) return `${path}.${missing} is required`
    for (const [key, property] of Object.entries(schema.properties ?? {})) {
      const problem =
        object[key] === undefined ? null : checkParams(property, object[key], property.title ?? `${path}.${key}`)
      if (problem) return problem
    }
  }
  return null
}

// What stops a document from working here: settings a widget refuses, and
// widgets this version does not have, which show as unavailable.
export function inspectDocument(document: DashboardDocument, registry: WidgetRegistry) {
  const unknown = new Set<string>()
  const invalid: string[] = []
  for (const { key, use, params } of document.widgets) {
    const widget = registry.get(use)
    const problem = widget && checkParams(widget.params, params)
    if (!widget) unknown.add(use)
    if (problem) invalid.push(`Widget ${key}: ${problem}`)
  }
  return { unknown: [...unknown], invalid }
}
