import { cn } from '@/lib/utils'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

const STEPS = 7

type HeatmapProps = {
  values: number[]
  rows: number
  columns: number
  domain: [number, number]
  rowLabel: (row: number) => string
  cellLabel: (row: number, column: number) => string
  format: (v: number) => string
  cellClassName?: string
  rowLabelClassName?: string
  // Values at or below the domain minimum render as an empty cell instead of the lowest step.
  emptyAtMin?: boolean
  selected?: [number, number]
  onSelect?: (row: number, column: number) => void
}

function step(v: number, [min, max]: [number, number]) {
  const ratio = (v - min) / (max - min || 1)
  return Math.min(STEPS, Math.max(1, Math.ceil(ratio * STEPS)))
}

export function Heatmap({
  values,
  rows,
  columns,
  domain,
  rowLabel,
  cellLabel,
  format,
  cellClassName = 'h-7',
  rowLabelClassName = 'leading-7',
  emptyAtMin = false,
  selected,
  onSelect,
}: HeatmapProps) {
  return (
    <div className="space-y-3">
      <div className="grid gap-[2px]" style={{ gridTemplateColumns: `auto repeat(${columns}, minmax(0, 1fr))` }}>
        {Array.from({ length: rows }, (_, row) => (
          <div key={row} className="contents">
            <div className={cn('pr-3 font-mono text-[11px] text-muted-foreground', rowLabelClassName)}>
              {rowLabel(row)}
            </div>
            {Array.from({ length: columns }, (_, column) => {
              const v = values[row * columns + column]
              const empty = emptyAtMin && v <= domain[0]
              return (
                <Tooltip key={column}>
                  <TooltipTrigger asChild>
                    <button
                      type="button"
                      aria-label={`${cellLabel(row, column)}: ${format(v)}`}
                      aria-pressed={onSelect ? selected?.[0] === row && selected[1] === column : undefined}
                      onClick={onSelect && (() => onSelect(row, column))}
                      className={cn(
                        'rounded-sm outline-offset-1 transition-opacity hover:opacity-80 focus-visible:outline-2 focus-visible:outline-ring',
                        empty && 'bg-muted',
                        selected?.[0] === row &&
                          selected[1] === column &&
                          'ring-2 ring-foreground ring-offset-1 ring-offset-panel',
                        cellClassName,
                      )}
                      style={empty ? undefined : { background: `var(--seq-${step(v, domain)})` }}
                    />
                  </TooltipTrigger>
                  <TooltipContent>
                    <span className="font-semibold tabular-nums">{format(v)}</span> {cellLabel(row, column)}
                  </TooltipContent>
                </Tooltip>
              )
            })}
          </div>
        ))}
      </div>
      <div className="flex items-center gap-2 text-[11px] text-muted-foreground tabular-nums">
        {format(domain[0])}
        <div className="flex h-2 w-32 overflow-hidden rounded-sm">
          {Array.from({ length: STEPS }, (_, i) => (
            <span key={i} className="flex-1" style={{ background: `var(--seq-${i + 1})` }} />
          ))}
        </div>
        {format(domain[1])}
      </div>
    </div>
  )
}
