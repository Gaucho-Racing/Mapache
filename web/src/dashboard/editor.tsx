import { Plus } from 'lucide-react'
import { useId, useState, type FormEvent } from 'react'
import { Field, FormError } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { DOC_SCHEMA, parseDocument, parseJSON, type DashboardDocument, type WidgetPlacement } from './doc'
import { settle } from './layout'
import { useCatalog, type CatalogSignal } from './query'
import { useRuntime } from './runtime'
import { checkParams, inspectDocument, type JSONSchema } from './widget'

type Params = Record<string, unknown>

const FIELD =
  'w-full rounded-md border border-input bg-panel-raised px-3 py-1.5 text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50'

export function AddWidgetMenu({
  document,
  disabled,
  onAdd,
}: {
  document: DashboardDocument
  disabled: boolean
  onAdd: (d: DashboardDocument) => void
}) {
  const { registry } = useRuntime()
  const add = (use: string) => {
    const widget = registry.get(use)!
    const taken = new Set(document.widgets.map((w) => w.key))
    const base = widget.id.split('.').at(-1)!
    let n = 1
    while (taken.has(`${base}-${n}`)) n++
    const y = Math.max(0, ...document.widgets.map((w) => w.at.y + w.at.h))
    const placement = { key: `${base}-${n}`, use, params: { ...widget.defaults }, at: { x: 0, y, ...widget.size } }
    onAdd({ ...document, widgets: settle([...document.widgets, placement]) })
    requestAnimationFrame(() =>
      window.document.querySelector(`[data-widget="${placement.key}"]`)?.scrollIntoView({ block: 'nearest' }),
    )
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm" disabled={disabled}>
          <Plus />
          Add widget
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="max-h-[70vh] w-80 overflow-y-auto">
        {[...registry].map(([use, widget]) => (
          <DropdownMenuItem key={use} onSelect={() => add(use)} className="flex-col items-start gap-0.5">
            <span className="font-medium">{widget.name}</span>
            <span className="text-xs text-muted-foreground">{widget.summary}</span>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

type SettingsProps = { placement: WidgetPlacement; onSave: (params: Params) => void; onClose: () => void }

export function SettingsDialog({ placement, onSave, onClose }: SettingsProps) {
  const { registry, vehicleID } = useRuntime()
  const catalog = useCatalog(vehicleID)
  const widget = registry.get(placement.use)
  const [params, setParams] = useState<Params>(placement.params)
  const [error, setError] = useState<string | null>(null)
  const fields = Object.entries(widget?.params.properties ?? {})

  const save = (e: FormEvent) => {
    e.preventDefault()
    const problem = widget ? checkParams(widget.params, params) : null
    setError(problem && `${problem.charAt(0).toUpperCase()}${problem.slice(1)}.`)
    if (!problem) onSave(params)
  }
  // Clearing a field drops the key, so the widget falls back to its default.
  const set = (key: string, value: unknown) => {
    const { [key]: _, ...rest } = params
    setParams(value === undefined ? rest : { ...rest, [key]: value })
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <form onSubmit={save} className="space-y-4">
          <DialogHeader>
            <DialogTitle>{widget?.name ?? placement.use} settings</DialogTitle>
            <DialogDescription>
              {widget?.summary ??
                'This version of Mapache does not include this widget. Its settings are kept as they are.'}
            </DialogDescription>
          </DialogHeader>
          {widget && fields.length === 0 && <p className="text-sm text-muted-foreground">Nothing to set.</p>}
          {fields.map(([key, schema]) => (
            <SchemaField
              key={key}
              name={key}
              schema={schema}
              value={params[key]}
              catalog={catalog}
              onChange={(value) => set(key, value)}
            />
          ))}
          <FormError error={error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit">Apply</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

type FieldProps = {
  name: string
  schema: JSONSchema
  value: unknown
  catalog: CatalogSignal[]
  onChange: (value: unknown) => void
}

function SchemaField({ name, schema, value, catalog, onChange }: FieldProps) {
  const label = schema.title ?? name
  if (schema.type === 'array' && schema.items?.format === 'signal') {
    return <SignalList label={label} value={Array.isArray(value) ? value : []} catalog={catalog} onChange={onChange} />
  }
  if (schema.type === 'boolean') {
    return (
      <label className="flex items-center gap-2 text-sm font-medium">
        <Checkbox
          checked={Boolean(value ?? schema.default)}
          onCheckedChange={(checked) => onChange(checked === true)}
        />
        {label}
      </label>
    )
  }
  if (schema.enum || schema.format === 'signal') {
    const current = value ?? schema.default
    const options = (schema.enum ?? catalog.map((s) => s.name)).map((v) => ({
      value: String(v),
      raw: v,
      label: catalog.find((s) => s.name === v)?.label ?? String(v),
    }))
    const known = options.some((o) => o.raw === current)
    return (
      <Field label={label}>
        <select
          className={FIELD}
          value={String(current ?? '')}
          onChange={(e) => onChange(options.find((o) => o.value === e.target.value)?.raw)}
        >
          {!known && <option value={String(current ?? '')}>{String(current ?? 'Choose one')}</option>}
          {options.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      </Field>
    )
  }
  if (schema.type === 'number' || schema.type === 'integer') {
    return (
      <Field label={label}>
        <Input
          type="number"
          step={schema.type === 'integer' ? 1 : 'any'}
          min={schema.minimum}
          max={schema.maximum}
          placeholder={schema.default === undefined ? undefined : String(schema.default)}
          value={typeof value === 'number' ? value : ''}
          onChange={(e) => onChange(e.target.value === '' ? undefined : e.target.valueAsNumber)}
        />
      </Field>
    )
  }
  if (schema.type === 'string') {
    return (
      <Field label={label}>
        <Input value={typeof value === 'string' ? value : ''} onChange={(e) => onChange(e.target.value || undefined)} />
      </Field>
    )
  }
  return <p className="text-sm text-muted-foreground">Edit {label} in the layout JSON.</p>
}

type SignalListProps = {
  label: string
  value: string[]
  catalog: CatalogSignal[]
  onChange: (value: string[]) => void
}

function SignalList({ label, value, catalog, onChange }: SignalListProps) {
  const id = useId()
  const [filter, setFilter] = useState('')
  const text = filter.trim().toLowerCase()
  const known = new Set(catalog.map((s) => s.name))
  const options = [
    ...value.filter((n) => !known.has(n)).map((name) => ({ name, label: name, unit: 'not on this vehicle' })),
    ...catalog,
  ].filter((s) => `${s.name} ${s.label}`.toLowerCase().includes(text))
  return (
    <fieldset className="space-y-1.5" aria-labelledby={id}>
      <legend id={id} className="text-sm font-medium">
        {label}
      </legend>
      <Input
        type="search"
        placeholder="Filter signals"
        aria-label="Filter signals"
        value={filter}
        onChange={(e) => setFilter(e.target.value)}
      />
      <div className="max-h-56 overflow-y-auto rounded-md border p-1">
        {options.map((s) => (
          <label key={s.name} className="flex items-center gap-2 rounded px-2 py-1 text-sm hover:bg-muted">
            <Checkbox
              checked={value.includes(s.name)}
              onCheckedChange={(checked) =>
                onChange(checked === true ? [...value, s.name] : value.filter((n) => n !== s.name))
              }
            />
            <span className="flex-1 truncate">{s.label}</span>
            <span className="font-mono text-[11px] text-muted-foreground">{s.unit}</span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}

type JSONProps = { document: DashboardDocument; onApply: (d: DashboardDocument) => void; onClose: () => void }

export function JSONDialog({ document, onApply, onClose }: JSONProps) {
  const { registry } = useRuntime()
  const [text, setText] = useState(() => JSON.stringify(document, null, 2))
  const [error, setError] = useState<string | null>(null)
  const apply = (e: FormEvent) => {
    e.preventDefault()
    try {
      const next = parseDocument(parseJSON(text), DOC_SCHEMA)
      const { unknown, invalid } = inspectDocument(next, registry)
      const added = unknown.filter((use) => !document.widgets.some((w) => w.use === use))
      if (added.length) return setError(`There is no widget called ${added.join(' or ')}.`)
      if (invalid.length) return setError(`${invalid[0]}.`)
      onApply({ ...next, widgets: settle(next.widgets) })
    } catch (e) {
      const message = e instanceof Error ? e.message : String(e)
      setError(`${message.charAt(0).toUpperCase()}${message.slice(1)}.`)
    }
  }
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-2xl">
        <form onSubmit={apply} className="space-y-4">
          <DialogHeader>
            <DialogTitle>Layout JSON</DialogTitle>
            <DialogDescription>Every widget, its settings and where it sits on the 12-column grid.</DialogDescription>
          </DialogHeader>
          <textarea
            aria-label="Layout JSON"
            className={`${FIELD} h-96 font-mono text-xs`}
            spellCheck={false}
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
          <FormError error={error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit">Apply</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
