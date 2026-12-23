import { createContext, useContext } from 'react'
import type { WidgetRegistry } from './widget'

export type Runtime = { registry: WidgetRegistry; vehicleID: string }

export const RuntimeContext = createContext<Runtime | null>(null)

export function useRuntime() {
  const runtime = useContext(RuntimeContext)
  if (!runtime) throw new Error('useRuntime must be used inside a dashboard runtime')
  return runtime
}
