import { ChevronDown, Plus, X } from 'lucide-react'
import { Popover as PopoverPrimitive } from 'radix-ui'
import { useState, type ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Segmented } from '@/components/ui/segmented'
import type { Catalog, CatalogFunction } from '@/lib/query'
import { argNames, chainable, defaultArgs, nameOf, type BuilderFilter, type Built } from '@/lib/query-builder'
import { cn } from '@/lib/utils'

export type DeviceOption = { id: string; name: string }

const intervals = ['', '10ms', '100ms', '250ms', '500ms', '1s', '5s', '10s', '1m']

const groups: [string, string[]][] = [
  ['Change', ['derivative', 'rate', 'diff', 'integral', 'cumsum']],
  ['Smoothing', ['moving_avg', 'moving_median', 'ewma']],
  ['Windows', ['moving_sum', 'moving_min', 'moving_max', 'zscore']],
  ['Bounds', ['clamp', 'clamp_min', 'clamp_max', 'default']],
  ['Math', ['abs', 'round', 'ceil', 'floor', 'sqrt', 'pow', 'exp', 'ln', 'log10', 'log2']],
]

const filterLabels: Record<string, string> = { device: 'Device', upload: 'Upload', schema: 'CAN schema' }

export function QueryBuilder({
  value,
  onChange,
  catalog,
  signals,
  devices,
}: {
  value: Built
  onChange: (b: Built) => void
  catalog: Catalog
  signals: string[]
  devices: DeviceOption[]
}) {
  const set = (patch: Partial<Built>) => onChange({ ...value, ...patch })
  const fns = new Map(catalog.functions.filter(chainable).map((f) => [nameOf(f), f]))
  const deviceName = (id: string) => devices.find((d) => d.id === id)?.name ?? id

  return (
    <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1.5">
      <Pick
        label="Aggregation"
        value={value.agg}
        options={catalog.aggs.map((a) => [a, a])}
        onChange={(agg) => set({ agg })}
      />
      <Combobox
        aria-label="Signal"
        placeholder="Signal"
        value={value.signal}
        onValueChange={(signal) => set({ signal: signal.trim().toLowerCase() })}
        options={signals}
        optionClassName="font-mono text-xs"
        className="h-8 w-64 font-mono text-[13px]"
      />

      {value.filters.map((f, i) => (
        <Chip
          key={`${f.key}:${f.value}:${i}`}
          onRemove={() => set({ filters: value.filters.filter((_, j) => j !== i) })}
          removeLabel={`Remove ${f.key} filter`}
        >
          <span className="text-muted-foreground">
            {f.negate ? 'not ' : ''}
            {f.key}
          </span>
          <span className="max-w-40 truncate">{f.key === 'device' ? deviceName(f.value) : f.value}</span>
        </Chip>
      ))}
      <FilterAdder devices={devices} onAdd={(f) => set({ filters: [...value.filters, f] })} />

      <Pick
        label="Rollup interval"
        prefix="every"
        value={value.interval}
        options={intervals.map((i) => [i, i || 'auto'])}
        onChange={(interval) => set({ interval })}
      />
      <Pick
        label="Fill empty buckets"
        prefix="fill"
        value={value.fill}
        options={[['', 'none'], ...catalog.fill_modes.filter((m) => m !== 'null').map((m): [string, string] => [m, m])]}
        onChange={(fill) => set({ fill })}
      />

      {value.steps.map((s, i) => {
        const f = fns.get(s.fn)
        const names = f ? argNames(f) : []
        const updateArg = (j: number, v: string) =>
          set({
            steps: value.steps.map((x, k) =>
              k === i ? { ...x, args: names.map((_, n) => (n === j ? v : (x.args[n] ?? ''))) } : x,
            ),
          })
        return (
          <Chip
            key={`${s.fn}:${i}`}
            accent
            onRemove={() => set({ steps: value.steps.filter((_, j) => j !== i) })}
            removeLabel={`Remove ${s.fn}`}
            title={f?.doc}
          >
            <span>{s.fn}</span>
            {names.map((n, j) => (
              <input
                key={n}
                aria-label={`${s.fn} ${n.replace('?', '')}`}
                placeholder={n.replace('?', '')}
                value={s.args[j] ?? ''}
                onChange={(e) => updateArg(j, e.target.value.replace(/[^0-9a-z.-]/gi, ''))}
                className="h-6 w-16 rounded border bg-panel px-1.5 font-mono text-xs outline-none placeholder:text-subtle-foreground focus-visible:border-ring"
              />
            ))}
          </Chip>
        )
      })}
      <FunctionAdder
        fns={fns}
        onAdd={(f) => set({ steps: [...value.steps, { fn: nameOf(f), args: defaultArgs(f) }] })}
      />
    </div>
  )
}

function Pick({
  label,
  prefix,
  value,
  options,
  onChange,
}: {
  label: string
  prefix?: string
  value: string
  options: [string, string][]
  onChange: (v: string) => void
}) {
  const current = options.find(([v]) => v === value)?.[1] ?? value
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm" aria-label={label} className="h-8 gap-1 px-2.5 font-mono text-[13px]">
          {prefix && <span className="font-sans text-muted-foreground">{prefix}</span>}
          {current}
          <ChevronDown className="text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="max-h-80 min-w-32">
        {options.map(([v, l]) => (
          <DropdownMenuItem key={v || 'none'} onSelect={() => onChange(v)} className="font-mono text-[13px]">
            <span className={cn('flex-1', v === value && 'text-hud')}>{l}</span>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function Chip({
  children,
  accent,
  title,
  onRemove,
  removeLabel,
}: {
  children: ReactNode
  accent?: boolean
  title?: string
  onRemove: () => void
  removeLabel: string
}) {
  return (
    <span
      title={title}
      className={cn(
        'flex h-8 items-center gap-1.5 rounded-md border bg-panel-raised pr-1 pl-2.5 font-mono text-[13px]',
        accent && 'border-hud/40',
      )}
    >
      {children}
      <button
        type="button"
        aria-label={removeLabel}
        onClick={onRemove}
        className="flex size-6 items-center justify-center rounded text-muted-foreground outline-none hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50"
      >
        <X className="size-3.5" />
      </button>
    </span>
  )
}

function FunctionAdder({ fns, onAdd }: { fns: Map<string, CatalogFunction>; onAdd: (f: CatalogFunction) => void }) {
  const known = new Set(groups.flatMap(([, names]) => names))
  const rest = [...fns.keys()].filter((n) => !known.has(n))
  const all: [string, string[]][] = rest.length ? [...groups, ['Other', rest]] : groups
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="sm" className="h-8 px-2 text-muted-foreground">
          <Plus />
          Function
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="max-h-96 w-80">
        {all.map(([group, names], gi) => {
          const present = names.filter((n) => fns.has(n))
          if (present.length === 0) return null
          return (
            <div key={group}>
              {gi > 0 && <DropdownMenuSeparator />}
              <DropdownMenuLabel className="text-xs font-medium text-muted-foreground">{group}</DropdownMenuLabel>
              {present.map((n) => {
                const f = fns.get(n)!
                return (
                  <DropdownMenuItem key={n} onSelect={() => onAdd(f)} className="flex-col items-start gap-0">
                    <span className="font-mono text-[13px]">{f.signature}</span>
                    <span className="text-xs text-muted-foreground">{f.doc}</span>
                  </DropdownMenuItem>
                )
              })}
            </div>
          )
        })}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function FilterAdder({ devices, onAdd }: { devices: DeviceOption[]; onAdd: (f: BuilderFilter) => void }) {
  const [open, setOpen] = useState(false)
  const [key, setKey] = useState<'device' | 'upload' | 'schema'>('device')
  const [negate, setNegate] = useState(false)
  const [value, setValue] = useState('')

  const resolved = key === 'device' ? (devices.find((d) => d.name === value)?.id ?? value.trim()) : value.trim()
  const add = () => {
    if (!resolved) return
    onAdd({ key, value: resolved, negate })
    setValue('')
    setNegate(false)
    setOpen(false)
  }

  return (
    <PopoverPrimitive.Root open={open} onOpenChange={setOpen}>
      <PopoverPrimitive.Trigger asChild>
        <Button variant="ghost" size="sm" className="h-8 px-2 text-muted-foreground">
          <Plus />
          Filter
        </Button>
      </PopoverPrimitive.Trigger>
      <PopoverPrimitive.Portal>
        <PopoverPrimitive.Content
          align="start"
          sideOffset={4}
          className="z-50 w-80 space-y-3 rounded-md border bg-popover p-3 text-popover-foreground shadow-md"
        >
          <Segmented
            label="Filter on"
            value={key}
            onChange={(k) => {
              setKey(k)
              setValue('')
            }}
            options={(['device', 'upload', 'schema'] as const).map((k) => ({ value: k, label: filterLabels[k] }))}
            className="w-full"
          />
          <Segmented
            label="Match"
            value={negate ? 'exclude' : 'include'}
            onChange={(v) => setNegate(v === 'exclude')}
            options={[
              { value: 'include', label: 'Only' },
              { value: 'exclude', label: 'Everything but' },
            ]}
            className="w-full"
          />
          <form
            onSubmit={(e) => {
              e.preventDefault()
              add()
            }}
            className="flex gap-2"
          >
            {key === 'device' ? (
              <Combobox
                aria-label="Device"
                placeholder="Device"
                value={value}
                onValueChange={setValue}
                options={devices.map((d) => d.name)}
                className="h-8"
              />
            ) : (
              <Input
                aria-label={filterLabels[key]}
                placeholder={key === 'upload' ? 'upl_…' : 'Schema ID'}
                value={value}
                onChange={(e) => setValue(e.target.value)}
                className="h-8 font-mono"
              />
            )}
            <Button type="submit" size="sm" disabled={!resolved}>
              Add
            </Button>
          </form>
        </PopoverPrimitive.Content>
      </PopoverPrimitive.Portal>
    </PopoverPrimitive.Root>
  )
}
