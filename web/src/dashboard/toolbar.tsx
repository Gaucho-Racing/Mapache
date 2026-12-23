import { ChevronDown, Maximize2, Pause, Play, X } from 'lucide-react'
import { useRef, useState, type ReactNode } from 'react'
import { toast } from 'sonner'
import { TimingValue } from '@/components/hud/timing'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { errorMessage } from '@/lib/api'
import { download } from '@/lib/download'
import { selectionCsv } from './export-csv'
import { comparedLaps, formatLap, formatSeconds, formatX, SECOND, setText, spanColor, timeAt } from './kit'
import { usePlanner, type Lap } from './query'
import { useRuntime } from './runtime'
import { compareSelection, fastestFirst, useLaps, zoomToSelection } from './shortcuts'
import { useFrame, useView, useViewStore } from './store'
import type { ViewState } from './view'

const RATES = [0.25, 0.5, 1, 2, 5, 10]
const WINDOWS = [30, 120, 600]

const wholeState = (s: ViewState) => s
export function ViewToolbar() {
  const store = useViewStore()
  const view = useView(wholeState)
  const laps = useLaps()
  return (
    <div className="flex flex-wrap items-center gap-2" role="toolbar" aria-label="Playback and view">
      <Playback />
      <RangeMenu laps={laps} />
      <Button
        variant="outline"
        size="sm"
        onClick={() => store.dispatch({ type: 'reset' })}
        aria-label="Show the whole session"
      >
        <Maximize2 />
        Reset
      </Button>
      {comparedLaps(view).map((span, i, compared) => (
        <span key={span.id} className="flex h-8 items-center gap-1.5 rounded-md border pr-1 pl-2.5 text-sm">
          <span className="h-0.5 w-3" style={{ background: `var(--${spanColor(i)})` }} />
          {span.label}
          <Button
            variant="ghost"
            size="icon-xs"
            aria-label={`Remove ${span.label}`}
            onClick={() => {
              const spans = compared.filter((s) => s.id !== span.id)
              store.dispatch(spans.length ? { type: 'setSpans', spans } : { type: 'reset' })
            }}
          >
            <X />
          </Button>
        </span>
      ))}
      {view.selection.length > 0 && <SelectionBar view={view} laps={laps} />}
    </div>
  )
}

function Playback() {
  const store = useViewStore()
  const clock = useRef<HTMLSpanElement>(null)
  const [playing, setPlaying] = useState(false)
  const [rate, setRate] = useState(1)
  useFrame((frame) => {
    setText(clock.current, formatX(store.getState(), frame.playhead, 1))
    setPlaying(frame.playing)
    setRate(frame.rate)
  })
  return (
    <div className="flex items-center gap-1">
      <Button
        size="icon-sm"
        aria-label={playing ? 'Pause' : 'Play'}
        onClick={() => store.dispatch({ type: playing ? 'pause' : 'play' })}
      >
        {playing ? <Pause /> : <Play />}
      </Button>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="outline" size="sm" aria-label="Playback speed">
            {rate}×
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start">
          {RATES.map((r) => (
            <DropdownMenuItem key={r} onSelect={() => store.dispatch({ type: 'setRate', rate: r })}>
              {r}×
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      <span ref={clock} className="min-w-16 px-1 font-mono text-sm tabular-nums" aria-label="Playhead" />
    </div>
  )
}

function RangeMenu({ laps }: { laps: Lap[] }) {
  const store = useViewStore()
  const view = useView((s) => s.view)
  const show = (seconds: number) => {
    const { playhead } = store.getFast()
    store.dispatch({ type: 'setView', view: [playhead, playhead + seconds * SECOND] })
  }
  const best = fastestFirst(laps)[0]
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm">
          Showing {formatSeconds(view[1] - view[0], view[1] - view[0] < 10 * SECOND ? 1 : 0)}
          <ChevronDown className="text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="max-h-96 w-56 overflow-y-auto">
        <DropdownMenuItem onSelect={() => store.dispatch({ type: 'reset' })}>Whole session</DropdownMenuItem>
        {WINDOWS.map((s) => (
          <DropdownMenuItem key={s} onSelect={() => show(s)}>
            {s < 60 ? `${s} seconds` : `${s / 60} minutes`} from the playhead
          </DropdownMenuItem>
        ))}
        {laps.map((lap) => (
          <DropdownMenuItem key={lap.number} onSelect={() => store.dispatch({ type: 'focus', t0: lap.t0, t1: lap.t1 })}>
            <span className="flex-1">Lap {lap.number}</span>
            <TimingValue value={formatLap(lap.t1 - lap.t0)} timing={lap === best ? 'best' : null} />
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function SelectionBar({ view, laps }: { view: ViewState; laps: Lap[] }) {
  const store = useViewStore()
  const planner = usePlanner()
  const { vehicleID } = useRuntime()
  const [exporting, setExporting] = useState(false)
  const compare = view.spans.length === 1 ? compareSelection(view, laps) : null
  const length = view.selection.reduce((sum, [a, b]) => sum + b - a, 0)

  const exportCsv = async () => {
    setExporting(true)
    try {
      const { csv, readings, thinned } = await selectionCsv(planner, vehicleID, view, view.selection)
      download('mapache-selection.csv', csv, 'text/csv')
      toast.success(`Exported ${readings.toLocaleString()} readings`, {
        description: thinned ? 'Fast signals were thinned out. Select a shorter stretch for every reading.' : undefined,
      })
    } catch (error) {
      toast.error('Could not export the selection', { description: errorMessage(error) })
    } finally {
      setExporting(false)
    }
  }

  return (
    <div className="flex items-center gap-1 rounded-md border border-hud pl-2.5" role="group" aria-label="Selection">
      <span className="font-mono text-xs tabular-nums">{formatSeconds(length, 1)} selected</span>
      <Button variant="ghost" size="sm" onClick={() => zoomToSelection(view, store.dispatch)}>
        Zoom
      </Button>
      {compare && (
        <Button variant="ghost" size="sm" onClick={() => store.dispatch(compare)}>
          Compare laps
        </Button>
      )}
      <Button variant="ghost" size="sm" disabled={exporting} onClick={() => void exportCsv()}>
        Export CSV
      </Button>
      <Button
        variant="ghost"
        size="icon-xs"
        aria-label="Clear selection"
        onClick={() => store.dispatch({ type: 'select', ranges: [] })}
      >
        <X />
      </Button>
    </div>
  )
}

// The lap at the cursor, for the page header.
export function LapStrip() {
  const laps = useLaps()
  const view = useView(wholeState)
  const [current, setCurrent] = useState<number | null>(null)
  const clock = useRef<HTMLSpanElement>(null)
  useFrame((frame) => {
    const t = timeAt(view, 0, frame.at)
    const lap = t === null ? undefined : laps.find((l) => t >= l.t0 && t < l.t1)
    setCurrent(lap?.number ?? null)
    setText(clock.current, lap && t !== null ? formatLap(t - lap.t0) : '–')
  })
  const lap = laps.find((l) => l.number === current)
  const best = fastestFirst(laps)[0]
  const time = lap && lap.t1 - lap.t0
  return (
    <div className="hidden items-stretch divide-x rounded-lg border bg-panel lg:flex">
      <StripCell label="Lap">{current ?? '–'}</StripCell>
      <StripCell label="Into lap">
        <span ref={clock} className="inline-block min-w-14" />
      </StripCell>
      <StripCell label="Time">{time ? formatLap(time) : '–'}</StripCell>
      <StripCell label="Best">
        <TimingValue value={best ? formatLap(best.t1 - best.t0) : '–'} timing={best ? 'best' : null} />
      </StripCell>
    </div>
  )
}

function StripCell({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-baseline gap-1.5 px-3 py-1.5">
      <span className="text-[11px] text-muted-foreground">{label}</span>
      <span className="font-mono text-sm font-semibold tabular-nums">{children}</span>
    </div>
  )
}
