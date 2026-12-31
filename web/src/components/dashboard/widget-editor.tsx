import { useQuery } from '@tanstack/react-query'
import { ChevronDown, Plus, X } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { StatusIcon } from '@/components/dashboard/status'
import { WidgetBody } from '@/components/dashboard/widget'
import type { DeviceOption } from '@/components/query/query-builder'
import { QueryRows } from '@/components/query/query-rows'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Segmented } from '@/components/ui/segmented'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Textarea } from '@/components/ui/textarea'
import { useWidgetData } from '@/hooks/use-widget-data'
import { catalogQuery } from '@/lib/query'
import { plainQueries, resolveDraft, type Draft } from '@/lib/query-drafts'
import type { Timeframe } from '@/lib/timeframe'
import { reducers, widgetKinds, type Reducer, type Severity, type Widget } from '@/lib/widgets'

const widths = [
  { value: '3', label: '¼' },
  { value: '4', label: '⅓' },
  { value: '6', label: '½' },
  { value: '8', label: '⅔' },
  { value: '12', label: 'Full' },
] as const

const sizes = [
  { value: 'sm', label: 'Short' },
  { value: 'md', label: 'Medium' },
  { value: 'lg', label: 'Tall' },
] as const

const severities: { value: Severity; label: string }[] = [
  { value: 'good', label: 'Good' },
  { value: 'warning', label: 'Warning' },
  { value: 'serious', label: 'Serious' },
  { value: 'critical', label: 'Critical' },
]

type Props = {
  orgId: string
  vehicleId: string
  widget: Widget | null
  tf: Timeframe
  tz: string
  signals: string[]
  devices: DeviceOption[]
  onSave: (widget: Widget) => void
  onClose: () => void
}

export function WidgetEditor(props: Props) {
  return (
    <Sheet open={!!props.widget} onOpenChange={(open) => !open && props.onClose()}>
      <SheetContent className="w-full gap-0 overflow-y-auto sm:max-w-3xl">
        {props.widget && <Editor key={props.widget.id} {...props} widget={props.widget} />}
      </SheetContent>
    </Sheet>
  )
}

function Editor({
  orgId,
  vehicleId,
  widget: initial,
  tf,
  tz,
  signals,
  devices,
  onSave,
  onClose,
}: Props & { widget: Widget }) {
  const catalog = useQuery(catalogQuery)
  const [widget, setWidget] = useState<Widget>(initial)
  const [drafts, setDrafts] = useState<Draft[]>(initial.queries)
  const rows = useMemo(() => drafts.map((q) => resolveDraft(q, catalog.data)), [drafts, catalog.data])
  const [committed, setCommitted] = useState(() => plainQueries(initial.queries))
  const [dirty, setDirty] = useState(0)

  useEffect(() => {
    if (!dirty) return
    const timer = setTimeout(() => setCommitted(plainQueries(rows)), 400)
    return () => clearTimeout(timer)
  }, [dirty, rows])

  const preview = useMemo(() => ({ ...widget, queries: committed }), [widget, committed])
  const data = useWidgetData(orgId, vehicleId, preview, tf)
  const patch = (p: Partial<Widget>) => setWidget((w) => ({ ...w, ...p }))
  const visible = rows.filter((q) => !q.hidden).map((q) => q.name)
  const usesData = widget.kind !== 'note'

  return (
    <>
      <SheetHeader className="border-b px-6 py-4">
        <SheetTitle>{initial.title ? `Edit ${initial.title}` : 'New widget'}</SheetTitle>
        <SheetDescription>Changes preview over the dashboard's time range.</SheetDescription>
      </SheetHeader>

      <div className="space-y-6 px-6 py-5">
        <div className="rounded-xl border bg-panel p-4">
          <p className="mb-3 text-sm font-semibold">{widget.title || 'Untitled'}</p>
          <WidgetBody widget={preview} data={data} tz={tz} />
        </div>

        <Field label="Title">
          <Input value={widget.title} onChange={(e) => patch({ title: e.target.value })} placeholder="Untitled" />
        </Field>

        <Field label="Visualization">
          <Segmented
            value={widget.kind}
            options={widgetKinds}
            onChange={(kind) => patch({ kind })}
            label="Visualization"
          />
        </Field>

        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Width">
            <Segmented
              value={String(widget.width) as (typeof widths)[number]['value']}
              options={[...widths]}
              onChange={(w) => patch({ width: Number(w) as Widget['width'] })}
              label="Width"
            />
          </Field>
          <Field label="Height">
            <Segmented
              value={widget.height}
              options={[...sizes]}
              onChange={(height) => patch({ height })}
              label="Height"
            />
          </Field>
        </div>

        {usesData ? (
          <>
            <Field
              label="Queries"
              hint={
                widget.kind === 'route'
                  ? 'The first two visible queries are latitude and longitude; a third colors the route.'
                  : 'Hide a query to use it only inside formulas.'
              }
            >
              <QueryRows
                drafts={rows}
                setDrafts={(f) => setDrafts((qs) => f(qs.map((q) => resolveDraft(q, catalog.data))))}
                signals={signals}
                devices={devices}
                problem={data.problem}
                onBuilderChange={() => setDirty((n) => n + 1)}
                onRun={() => setCommitted(plainQueries(rows))}
              />
              {data.problem && !data.problem.query && (
                <p className="text-sm text-destructive">{data.problem.message}</p>
              )}
            </Field>

            <div className="grid gap-4 sm:grid-cols-3">
              <Field label="Unit">
                <Input
                  value={widget.unit ?? ''}
                  onChange={(e) => patch({ unit: e.target.value || undefined })}
                  placeholder="mph"
                />
              </Field>
              <Field label="Decimals">
                <Input
                  type="number"
                  min={0}
                  max={6}
                  value={widget.decimals ?? ''}
                  onChange={(e) =>
                    patch({
                      decimals: e.target.value === '' ? undefined : Math.max(0, Math.min(6, Number(e.target.value))),
                    })
                  }
                  placeholder="Auto"
                />
              </Field>
              <Field label="Interval">
                <Input
                  value={widget.interval ?? ''}
                  onChange={(e) => patch({ interval: e.target.value.trim() || undefined })}
                  placeholder="Auto"
                  className="font-mono"
                />
              </Field>
            </div>

            {(widget.kind === 'value' || widget.kind === 'bars') && (
              <Field label="Reduce each series to">
                <Segmented
                  value={widget.reducer ?? (widget.kind === 'bars' ? 'avg' : 'last')}
                  options={reducers}
                  onChange={(reducer) => patch({ reducer })}
                  label="Reducer"
                />
              </Field>
            )}

            {widget.kind === 'table' && (
              <Field label="Columns">
                <div className="flex flex-wrap gap-4">
                  {reducers.map((r) => {
                    const columns = widget.columns ?? ['min', 'avg', 'max', 'last']
                    return (
                      <label key={r.value} className="flex items-center gap-2 text-sm">
                        <Checkbox
                          checked={columns.includes(r.value)}
                          onCheckedChange={(on) =>
                            patch({
                              columns: reducers
                                .map((x) => x.value)
                                .filter((v): v is Reducer => (v === r.value ? !!on : columns.includes(v))),
                            })
                          }
                        />
                        {r.label}
                      </label>
                    )
                  })}
                </div>
              </Field>
            )}

            {visible.length > 0 && (
              <Field label="Series">
                <div className="space-y-2">
                  {visible.map((name) => (
                    <div key={name} className="flex items-center gap-2">
                      <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md border font-mono text-xs">
                        {name}
                      </span>
                      <Input
                        value={widget.labels?.[name] ?? ''}
                        onChange={(e) => patch({ labels: setKey(widget.labels, name, e.target.value) })}
                        placeholder={`Label for ${name}`}
                      />
                      {widget.kind !== 'timeseries' && widget.kind !== 'route' && (
                        <Input
                          value={widget.units?.[name] ?? ''}
                          onChange={(e) => patch({ units: setKey(widget.units, name, e.target.value) })}
                          placeholder={widget.unit || 'Unit'}
                          className="w-24"
                        />
                      )}
                    </div>
                  ))}
                </div>
              </Field>
            )}

            {widget.kind === 'value' && (
              <>
                <Field label="Thresholds" hint="The highest threshold a value reaches sets its status.">
                  <div className="space-y-2">
                    {(widget.thresholds ?? []).map((t, i) => (
                      <div key={i} className="flex items-center gap-2">
                        <span className="w-16 text-sm text-muted-foreground">At least</span>
                        <Input
                          type="number"
                          value={t.at}
                          onChange={(e) =>
                            patch({
                              thresholds: widget.thresholds!.map((x, j) =>
                                j === i ? { ...x, at: Number(e.target.value) } : x,
                              ),
                            })
                          }
                          className="w-28 font-mono"
                        />
                        <SeverityPick
                          value={t.severity}
                          onChange={(severity) =>
                            patch({ thresholds: widget.thresholds!.map((x, j) => (j === i ? { ...x, severity } : x)) })
                          }
                        />
                        <Remove onClick={() => patch({ thresholds: widget.thresholds!.filter((_, j) => j !== i) })} />
                      </div>
                    ))}
                    <Button
                      variant="ghost"
                      size="sm"
                      className="text-muted-foreground"
                      onClick={() =>
                        patch({ thresholds: [...(widget.thresholds ?? []), { at: 0, severity: 'warning' }] })
                      }
                    >
                      <Plus />
                      Add threshold
                    </Button>
                  </div>
                </Field>
                <Field label="Value names" hint="Show a word instead of a number, such as 2 → Serious.">
                  <div className="space-y-2">
                    {Object.entries(widget.mapping ?? {}).map(([k, v]) => (
                      <div key={k} className="flex items-center gap-2">
                        <Input value={k} readOnly className="w-20 font-mono" aria-label="Value" />
                        <span className="text-muted-foreground">→</span>
                        <Input
                          value={v}
                          onChange={(e) => patch({ mapping: { ...widget.mapping, [k]: e.target.value } })}
                        />
                        <Remove onClick={() => patch({ mapping: setKey(widget.mapping, k, '') })} />
                      </div>
                    ))}
                    <MappingAdder onAdd={(k, v) => patch({ mapping: { ...widget.mapping, [k]: v } })} />
                  </div>
                </Field>
              </>
            )}
          </>
        ) : (
          <Field label="Text">
            <Textarea rows={6} value={widget.text ?? ''} onChange={(e) => patch({ text: e.target.value })} />
          </Field>
        )}

        <div className="flex justify-end gap-2 pt-2">
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => onSave({ ...widget, queries: plainQueries(rows) })}>Save widget</Button>
        </div>
      </div>
    </>
  )
}

function setKey(record: Record<string, string> | undefined, key: string, value: string) {
  const next = { ...record }
  if (value) next[key] = value
  else delete next[key]
  return Object.keys(next).length ? next : undefined
}

function Field({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
  return (
    <div className="space-y-2">
      <div>
        <p className="text-sm font-medium">{label}</p>
        {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
      </div>
      {children}
    </div>
  )
}

function Remove({ onClick }: { onClick: () => void }) {
  return (
    <Button variant="ghost" size="icon" className="size-8 text-muted-foreground" aria-label="Remove" onClick={onClick}>
      <X />
    </Button>
  )
}

function SeverityPick({ value, onChange }: { value: Severity; onChange: (s: Severity) => void }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm" className="h-9 w-32 justify-start">
          <StatusIcon severity={value} className="size-3.5" />
          {severities.find((s) => s.value === value)?.label}
          <ChevronDown className="ml-auto text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start">
        {severities.map((s) => (
          <DropdownMenuItem key={s.value} onSelect={() => onChange(s.value)}>
            <StatusIcon severity={s.value} className="size-3.5" />
            {s.label}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function MappingAdder({ onAdd }: { onAdd: (key: string, value: string) => void }) {
  const [key, setKey] = useState('')
  const [value, setValue] = useState('')
  return (
    <form
      className="flex items-center gap-2"
      onSubmit={(e) => {
        e.preventDefault()
        if (key.trim() === '' || !Number.isFinite(Number(key)) || !value.trim()) return
        onAdd(String(Math.round(Number(key))), value.trim())
        setKey('')
        setValue('')
      }}
    >
      <Input
        value={key}
        onChange={(e) => setKey(e.target.value)}
        placeholder="0"
        className="w-20 font-mono"
        aria-label="Value"
      />
      <span className="text-muted-foreground">→</span>
      <Input value={value} onChange={(e) => setValue(e.target.value)} placeholder="Nominal" aria-label="Name" />
      <Button type="submit" variant="ghost" size="sm" className="text-muted-foreground">
        <Plus />
        Add
      </Button>
    </form>
  )
}
