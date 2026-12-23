import { useEffect, useMemo, useRef } from 'react'
import { compareLaps, SECOND } from './kit'
import { useQueryResults, type Lap, type Query } from './query'
import { useRuntime } from './runtime'
import { useView, useViewStore } from './store'
import { fromTime, sessionTimes, type Intent, type ViewState } from './view'

export function useLaps(): Lap[] {
  const { vehicleID } = useRuntime()
  const session = useView((s) => s.session)
  const queries = useMemo((): Query[] => {
    const [from, to] = sessionTimes({ session })
    return [{ kind: 'laps', from, to }]
  }, [session])
  return (useQueryResults(vehicleID, queries).data[0] as Lap[] | undefined) ?? []
}

export const fastestFirst = (laps: Lap[]) => [...laps].sort((a, b) => a.t1 - a.t0 - (b.t1 - b.t0))

// The laps a selection touches next to the fastest one, so there is always
// something to compare with.
export function compareSelection(view: ViewState, laps: Lap[]): Intent | null {
  const span = view.spans[0]
  const ranked = fastestFirst(laps)
  const touched = laps.filter((l) =>
    view.selection.some(([a, b]) => fromTime(view, span, l.t1) > a && fromTime(view, span, l.t0) < b),
  )
  if (!touched.length) return null
  const chosen = new Set([ranked[0], ...touched])
  if (chosen.size === 1 && ranked[1]) chosen.add(ranked[1])
  return compareLaps([...chosen])
}

export function zoomToSelection(view: ViewState, dispatch: (intent: Intent) => void) {
  if (view.selection.length) dispatch({ type: 'setView', view: [view.selection[0][0], view.selection.at(-1)![1]] })
}

const TYPING = 'input, textarea, select, [contenteditable], [role=dialog], [role=menu]'
const PRESSABLE = 'button, a, [role=checkbox]'

// Space play, J and L jump five seconds, arrows step, 1 to 9 show a lap, 0
// everything, Z zoom to the selection, C compare its laps, Escape clear it.
export function useViewShortcuts(onEdit: () => void) {
  const store = useViewStore()
  const laps = useLaps()
  const latest = useRef({ laps, onEdit })
  useEffect(() => {
    latest.current = { laps, onEdit }
  })
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const target = e.target instanceof Element ? e.target : null
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || target?.closest(TYPING)) return
      const view = store.getState()
      const { playhead, playing } = store.getFast()
      const step = (seconds: number) => store.dispatch({ type: 'seek', x: playhead + seconds * SECOND })
      const key = e.key.length === 1 ? e.key.toLowerCase() : e.key
      if (key === ' ' && target?.closest(PRESSABLE)) return
      if (/^[1-9]$/.test(key)) {
        const lap = latest.current.laps.find((l) => l.number === Number(key))
        if (lap) store.dispatch({ type: 'focus', t0: lap.t0, t1: lap.t1 })
      } else if (key === ' ' || key === 'k') store.dispatch({ type: playing ? 'pause' : 'play' })
      else if (key === 'j') step(-5)
      else if (key === 'l') step(5)
      else if (key === 'ArrowLeft') step(e.shiftKey ? -1 : -0.1)
      else if (key === 'ArrowRight') step(e.shiftKey ? 1 : 0.1)
      else if (key === '0') store.dispatch({ type: 'reset' })
      else if (key === 'z') zoomToSelection(view, store.dispatch)
      else if (key === 'c') {
        const compare = view.spans.length === 1 ? compareSelection(view, latest.current.laps) : null
        if (compare) store.dispatch(compare)
      } else if (key === 'Escape') store.dispatch({ type: 'select', ranges: [] })
      else if (key === 'e') latest.current.onEdit()
      else return
      e.preventDefault()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [store])
}
