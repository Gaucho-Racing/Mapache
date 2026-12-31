import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, X } from 'lucide-react'
import { Popover as PopoverPrimitive } from 'radix-ui'
import { useMemo, useState, type KeyboardEvent } from 'react'
import { PersonAvatar } from '@/components/app/person-avatar'
import { Field, FormError } from '@/components/app/form'
import { OptionCard, RadioCards, RadioOption } from '@/components/app/radio-option'
import { LayoutPreview } from '@/components/dashboard/layout-preview'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { useOrg } from '@/hooks/use-org'
import { useWhileOpen } from '@/hooks/use-while-open'
import { displayName, membersQuery, rolesQuery, type Member } from '@/lib/core'
import {
  dashboardVersionQuery,
  dashboardVersionsQuery,
  useCreateDashboard,
  useUpdateDashboard,
  widgetsOf,
  type Dashboard,
} from '@/lib/dashboards'
import { formatAgo } from '@/lib/format'
import { cn } from '@/lib/utils'
import { exampleWidgets, type Widget } from '@/lib/widgets'

type Start = 'blank' | 'example' | 'copy'

// NewDashboardDialog creates a personal dashboard, empty, from the example
// layout, or as a copy of widgets the caller passes in.
export function NewDashboardDialog({
  open,
  onOpenChange,
  copy,
  onCreated,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  copy?: { title: string; widgets: Widget[] }
  onCreated: (dashboard: Dashboard) => void
}) {
  const shown = useWhileOpen(open, copy)
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className={shown ? 'sm:max-w-md' : 'sm:max-w-xl'}>
        <DialogHeader>
          <DialogTitle>{shown ? 'Duplicate dashboard' : 'New dashboard'}</DialogTitle>
          <DialogDescription>
            Everyone in the organization can open it on any vehicle, and anyone who can create dashboards can edit it.
          </DialogDescription>
        </DialogHeader>
        <NewDashboardForm copy={shown} onDone={() => onOpenChange(false)} onCreated={onCreated} />
      </DialogContent>
    </Dialog>
  )
}

function NewDashboardForm({
  copy,
  onDone,
  onCreated,
}: {
  copy?: { title: string; widgets: Widget[] }
  onDone: () => void
  onCreated: (dashboard: Dashboard) => void
}) {
  const org = useOrg()
  const create = useCreateDashboard(org.id)
  const [title, setTitle] = useState(copy ? `${copy.title} copy` : '')
  const [start, setStart] = useState<Start>(copy ? 'copy' : 'blank')

  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        const widgets = start === 'copy' && copy ? copy.widgets : start === 'example' ? exampleWidgets : []
        create.mutate({ title: title.trim(), widgets }, { onSuccess: onCreated })
      }}
    >
      <Field label="Title">
        <Input value={title} onChange={(e) => setTitle(e.target.value)} required autoFocus maxLength={100} />
      </Field>
      {!copy && (
        <RadioCards label="Start from" className="grid-cols-2 gap-3">
          {templates.map((t) => (
            <TemplateTile key={t.value} template={t} selected={start === t.value} onSelect={() => setStart(t.value)} />
          ))}
        </RadioCards>
      )}
      <FormError error={create.error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={create.isPending || !title.trim()}>
          {copy ? 'Duplicate' : 'Create dashboard'}
        </Button>
      </div>
    </form>
  )
}

type Template = { value: Exclude<Start, 'copy'>; name: string; description: string; widgets: Widget[] }

const templates: Template[] = [
  {
    value: 'example',
    name: 'Example',
    description: 'Speed, map, video, G-forces and phone health from phone signals.',
    widgets: exampleWidgets,
  },
  { value: 'blank', name: 'Blank', description: 'An empty grid to build on.', widgets: [] },
]

function TemplateTile({
  template,
  selected,
  onSelect,
}: {
  template: Template
  selected: boolean
  onSelect: () => void
}) {
  return (
    <OptionCard selected={selected} onSelect={onSelect} className="flex flex-col overflow-hidden">
      <div className="aspect-[16/10] overflow-hidden border-b bg-background p-2.5">
        {template.widgets.length > 0 ? (
          <div className="size-full overflow-hidden">
            <LayoutPreview widgets={template.widgets} />
          </div>
        ) : (
          <div className="flex size-full items-center justify-center rounded-md border border-dashed text-muted-foreground">
            <Plus className="size-5" />
          </div>
        )}
      </div>
      <div className="px-3 py-2.5">
        <p className="font-medium">{template.name}</p>
        <p className="mt-0.5 text-xs text-muted-foreground">{template.description}</p>
      </div>
    </OptionCard>
  )
}

export function RenameDashboardDialog({
  dashboard,
  onOpenChange,
}: {
  dashboard: Dashboard | null
  onOpenChange: (open: boolean) => void
}) {
  const shown = useWhileOpen(dashboard !== null, dashboard)
  return (
    <Dialog open={dashboard !== null} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Rename dashboard</DialogTitle>
          <DialogDescription>Everyone in the organization sees the new title.</DialogDescription>
        </DialogHeader>
        {shown && <RenameForm key={shown.id} dashboard={shown} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function RenameForm({ dashboard, onDone }: { dashboard: Dashboard; onDone: () => void }) {
  const org = useOrg()
  const rename = useUpdateDashboard(org.id)
  const [title, setTitle] = useState(dashboard.title)
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        rename.mutate({ id: dashboard.id, title: title.trim() }, { onSuccess: onDone })
      }}
    >
      <Field label="Title">
        <Input value={title} onChange={(e) => setTitle(e.target.value)} required autoFocus maxLength={100} />
      </Field>
      <FormError error={rename.error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={rename.isPending || !title.trim()}>
          Rename
        </Button>
      </div>
    </form>
  )
}

// HistoryDialog lists saved versions. Restoring one loads it as unsaved
// changes, so nothing is replaced until the dashboard is saved again.
export function HistoryDialog({
  dashboard,
  open,
  onOpenChange,
  onRestore,
}: {
  dashboard: Dashboard
  open: boolean
  onOpenChange: (open: boolean) => void
  onRestore?: (widgets: Widget[], version: number) => void
}) {
  const org = useOrg()
  const client = useQueryClient()
  const versions = useQuery({ ...dashboardVersionsQuery(org.id, dashboard.id), enabled: open })
  const members = useQuery({ ...membersQuery(org.id), enabled: open })
  const [loading, setLoading] = useState<number | null>(null)
  const [error, setError] = useState<unknown>(null)
  const nameOf = (id: string | null) => {
    const m = members.data?.find((x) => x.entity_id === id)
    return m ? displayName(m) : 'Someone'
  }

  async function restore(version: number) {
    if (!onRestore) return
    setLoading(version)
    setError(null)
    try {
      const v = await client.fetchQuery(dashboardVersionQuery(org.id, dashboard.id, version))
      onRestore(widgetsOf(v.doc), version)
      onOpenChange(false)
    } catch (e) {
      setError(e)
    } finally {
      setLoading(null)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Version history</DialogTitle>
          <DialogDescription>
            {onRestore
              ? 'Restoring a version loads it as unsaved changes. Save to make it the current version.'
              : 'Every saved version of this dashboard.'}
          </DialogDescription>
        </DialogHeader>
        <FormError error={versions.error ?? error} />
        <ul className="max-h-80 divide-y overflow-y-auto rounded-lg border">
          {versions.isPending && <li className="px-3 py-2.5 text-sm text-muted-foreground">Loading…</li>}
          {versions.data?.map((v) => (
            <li key={v.version} className="flex items-center gap-3 px-3 py-2.5 text-sm">
              <span className="w-10 shrink-0 font-mono text-muted-foreground tabular-nums">v{v.version}</span>
              <div className="min-w-0 flex-1">
                <p className="truncate">{v.message || nameOf(v.created_by)}</p>
                <p className="text-xs text-muted-foreground">
                  {v.message ? `${nameOf(v.created_by)} · ` : ''}
                  {formatAgo(v.created_at)}
                </p>
              </div>
              {v.version === dashboard.version ? (
                <span className="text-xs text-muted-foreground">Current</span>
              ) : onRestore ? (
                <Button
                  size="sm"
                  variant="outline"
                  className="h-7"
                  disabled={loading !== null}
                  onClick={() => void restore(v.version)}
                >
                  {loading === v.version ? 'Loading…' : 'Restore'}
                </Button>
              ) : null}
            </li>
          ))}
        </ul>
      </DialogContent>
    </Dialog>
  )
}

export function EditingAccessDialog({
  dashboard,
  onOpenChange,
}: {
  dashboard: Dashboard | null
  onOpenChange: (open: boolean) => void
}) {
  const shown = useWhileOpen(dashboard !== null, dashboard)
  return (
    <Dialog open={dashboard !== null} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Editing access</DialogTitle>
          <DialogDescription>Everyone in the organization can open it. Choose who can change it.</DialogDescription>
        </DialogHeader>
        {shown && <EditingAccessForm key={shown.id} dashboard={shown} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function EditingAccessForm({ dashboard, onDone }: { dashboard: Dashboard; onDone: () => void }) {
  const org = useOrg()
  const members = useQuery(membersQuery(org.id))
  const update = useUpdateDashboard(org.id)
  const [restricted, setRestricted] = useState(dashboard.restricted)
  const [editors, setEditors] = useState(dashboard.editors)

  const roles = useQuery(rolesQuery(org.id))
  const able = useMemo(() => {
    const editing = new Set(
      (roles.data ?? [])
        .filter(
          (r) => r.system || r.permissions.includes('dashboards.create') || r.permissions.includes('dashboards.manage'),
        )
        .map((r) => r.id),
    )
    return new Set((members.data ?? []).filter((m) => m.roles.some((r) => editing.has(r.id))).map((m) => m.entity_id))
  }, [members.data, roles.data])
  const people = useMemo(
    () => (members.data ?? []).filter((m) => m.entity_type === 'user' && able.has(m.entity_id)),
    [members.data, able],
  )
  const everyone = useMemo(() => new Map((members.data ?? []).map((m) => [m.entity_id, m])), [members.data])
  const creator = dashboard.created_by ? everyone.get(dashboard.created_by) : undefined
  const listed = editors.flatMap((id) => everyone.get(id) ?? [])
  const candidates = people.filter((m) => m.entity_id !== dashboard.created_by && !editors.includes(m.entity_id))
  const changed =
    restricted !== dashboard.restricted ||
    editors.length !== dashboard.editors.length ||
    editors.some((id) => !dashboard.editors.includes(id))

  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        update.mutate({ id: dashboard.id, restricted, editors }, { onSuccess: onDone })
      }}
    >
      <RadioCards label="Who can edit">
        <RadioOption selected={!restricted} onSelect={() => setRestricted(false)}>
          <p className="font-medium">Anyone who can create dashboards</p>
          <p className="text-muted-foreground">They can edit, rename and archive it.</p>
        </RadioOption>
        <RadioOption selected={restricted} onSelect={() => setRestricted(true)}>
          <p className="font-medium">Only specific people</p>
          <p className="text-muted-foreground">
            {creator ? displayName(creator) : 'Its creator'}, people who manage dashboards, and the people you add.
          </p>
        </RadioOption>
      </RadioCards>

      {restricted && (
        <div className="space-y-2">
          <MemberPicker
            members={candidates}
            onPick={(m) => setEditors((list) => [...list, m.entity_id])}
            disabled={members.isPending || roles.isPending}
          />
          <ul className="max-h-64 divide-y overflow-y-auto rounded-lg border">
            {creator && <PersonRow person={creator} note="Creator" />}
            {listed.map((m) => (
              <PersonRow
                key={m.entity_id}
                person={m}
                note={roles.data && !able.has(m.entity_id) ? "Can't create dashboards" : undefined}
                onRemove={() => setEditors((list) => list.filter((id) => id !== m.entity_id))}
              />
            ))}
            {listed.length === 0 && (
              <li className="px-3 py-2.5 text-sm text-muted-foreground">No one else added yet.</li>
            )}
          </ul>
        </div>
      )}

      <FormError error={members.error ?? roles.error ?? update.error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={update.isPending || !changed}>
          Save
        </Button>
      </div>
    </form>
  )
}

function PersonRow({ person, note, onRemove }: { person: Member; note?: string; onRemove?: () => void }) {
  return (
    <li className="flex items-center gap-3 px-3 py-2 text-sm">
      <PersonAvatar person={person} className="size-7" />
      <div className="min-w-0 flex-1">
        <p className="truncate font-medium">{displayName(person)}</p>
        <p className="truncate text-xs text-muted-foreground">{person.email}</p>
      </div>
      {note && <span className="text-xs text-muted-foreground">{note}</span>}
      {onRemove && (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-7"
          aria-label={`Remove ${displayName(person)}`}
          onClick={onRemove}
        >
          <X />
        </Button>
      )}
    </li>
  )
}

function MemberPicker({
  members,
  onPick,
  disabled,
}: {
  members: Member[]
  onPick: (member: Member) => void
  disabled?: boolean
}) {
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(0)
  const q = query.trim().toLowerCase()
  const matches = members
    .filter((m) => !q || displayName(m).toLowerCase().includes(q) || m.email.toLowerCase().includes(q))
    .slice(0, 8)
  const shown = open && matches.length > 0

  function pick(m: Member) {
    onPick(m)
    setQuery('')
    setActive(0)
  }

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      setOpen(true)
      const step = e.key === 'ArrowDown' ? 1 : -1
      setActive((i) => (i + step + matches.length) % Math.max(matches.length, 1))
    } else if (e.key === 'Enter') {
      e.preventDefault()
      if (shown && matches[active]) pick(matches[active])
    } else if (e.key === 'Escape' && shown) {
      e.preventDefault()
      e.stopPropagation()
      setOpen(false)
    }
  }

  return (
    <PopoverPrimitive.Root open={shown} onOpenChange={setOpen}>
      <PopoverPrimitive.Anchor asChild>
        <div>
          <Input
            role="combobox"
            aria-expanded={shown}
            aria-autocomplete="list"
            autoComplete="off"
            placeholder={
              members.length > 0 || disabled
                ? 'Add people by name or email'
                : 'Everyone who can create dashboards is added'
            }
            disabled={disabled || members.length === 0}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value)
              setActive(0)
              setOpen(true)
            }}
            onFocus={() => setOpen(true)}
            onClick={() => setOpen(true)}
            onBlur={() => setOpen(false)}
            onKeyDown={onKeyDown}
          />
        </div>
      </PopoverPrimitive.Anchor>
      <PopoverPrimitive.Portal>
        <PopoverPrimitive.Content
          align="start"
          sideOffset={4}
          onOpenAutoFocus={(e) => e.preventDefault()}
          onCloseAutoFocus={(e) => e.preventDefault()}
          className="z-50 w-(--radix-popover-trigger-width) rounded-md border bg-popover p-1 text-popover-foreground shadow-md"
        >
          <div role="listbox" className="max-h-64 overflow-y-auto">
            {matches.map((m, i) => (
              <div
                key={m.entity_id}
                role="option"
                aria-selected={i === active}
                onMouseDown={(e) => e.preventDefault()}
                onMouseMove={() => setActive(i)}
                onClick={() => pick(m)}
                className={cn(
                  'flex cursor-default items-center gap-2.5 rounded-sm px-2 py-1.5 text-sm select-none',
                  i === active && 'bg-muted',
                )}
              >
                <PersonAvatar person={m} className="size-6" />
                <span className="min-w-0 flex-1 truncate">{displayName(m)}</span>
                <span className="truncate text-xs text-muted-foreground">{m.email}</span>
              </div>
            ))}
          </div>
        </PopoverPrimitive.Content>
      </PopoverPrimitive.Portal>
    </PopoverPrimitive.Root>
  )
}
