import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Bookmark, Check, ChevronDown, Trash2 } from 'lucide-react'
import { useState, type FormEvent, type ReactNode } from 'react'
import { toast } from 'sonner'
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
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { useOrg } from '@/hooks/use-org'
import { errorMessage } from '@/lib/api'
import {
  dashboardVersionQuery,
  dashboardVersionsQuery,
  savedViewsQuery,
  useCreateSavedView,
  useDeleteSavedView,
  usePublishDashboard,
  useSaveDashboard,
  type Dashboard,
} from '@/lib/core'
import { presetKey, PRESETS } from './presets'
import { useViewStore } from './store'
import { parseViewState } from './view'

type PickerProps = { dashboards: Dashboard[]; chosen: string | undefined; title: string }

export function DashboardPicker({ dashboards, chosen, title }: PickerProps) {
  const active = dashboards.filter((d) => !d.archived_at)
  const group = (label: string, items: { id: string; title: string; hint?: string }[]) =>
    items.length > 0 && (
      <>
        <DropdownMenuLabel className="text-xs text-muted-foreground">{label}</DropdownMenuLabel>
        {items.map((d) => (
          <DropdownMenuItem key={d.id} asChild>
            <Link to="." search={(prev) => ({ ...prev, dashboard: d.id, share: undefined })}>
              <span className="min-w-0 flex-1">
                <span className="block truncate">{d.title}</span>
                {d.hint && <span className="block truncate text-xs text-muted-foreground">{d.hint}</span>}
              </span>
              {d.id === chosen && <Check className="stroke-3" />}
            </Link>
          </DropdownMenuItem>
        ))}
        <DropdownMenuSeparator className="last:hidden" />
      </>
    )
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm" className="max-w-64" aria-label={`Dashboard: ${title}`}>
          <span className="truncate">{title}</span>
          <ChevronDown className="text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="max-h-[70vh] w-72 overflow-y-auto">
        {group(
          'Yours',
          active.filter((d) => d.scope === 'personal'),
        )}
        {group(
          'Templates',
          active.filter((d) => d.scope === 'template'),
        )}
        {group(
          'Built in',
          PRESETS.map((p) => ({ id: presetKey(p.id), title: p.name, hint: p.summary })),
        )}
        {group(
          'Archived',
          dashboards.filter((d) => d.archived_at),
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function FormDialog({
  title,
  description,
  submit,
  pending,
  error,
  onSubmit,
  onClose,
  children,
}: {
  title: string
  description: string
  submit: string
  pending: boolean
  error: unknown
  onSubmit: () => void
  onClose: () => void
  children?: ReactNode
}) {
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <form
          className="space-y-4"
          onSubmit={(e: FormEvent) => {
            e.preventDefault()
            onSubmit()
          }}
        >
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>{description}</DialogDescription>
          </DialogHeader>
          {children}
          <FormError error={error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={pending}>
              {submit}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

export function PublishDialog({
  dashboard,
  templates,
  onClose,
}: {
  dashboard: Dashboard
  templates: Dashboard[]
  onClose: () => void
}) {
  const org = useOrg()
  const publish = usePublishDashboard(org.id)
  const [target, setTarget] = useState(
    templates.some((t) => t.id === dashboard.forked_from) ? dashboard.forked_from! : '',
  )
  const [confirmed, setConfirmed] = useState<string | null>(null)
  const template = templates.find((t) => t.id === target)
  // Based on an older version, or not on this template at all: publishing
  // would drop changes this dashboard never had.
  const seen = template?.id === dashboard.forked_from && template?.version === dashboard.forked_from_version
  const replacing = template && !seen ? `${template.id}@${template.version}` : null
  return (
    <FormDialog
      title="Publish as a template"
      description="Everyone in the organization can open a template. Changing one makes a personal copy, so nobody edits it by accident."
      submit={target ? 'Update template' : 'Publish'}
      pending={publish.isPending || (replacing !== null && confirmed !== replacing)}
      error={publish.error}
      onClose={onClose}
      onSubmit={() =>
        publish.mutate(
          { id: dashboard.id, template: template && { id: template.id, replaces: template.version } },
          {
            onSuccess: (d) => {
              toast.success(target ? `${d.title} is now version ${d.version}` : `${d.title} is now a template`)
              onClose()
            },
          },
        )
      }
    >
      <Field label="Publish to">
        <select
          className="w-full rounded-md border border-input bg-panel-raised px-3 py-1.5 text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
          value={target}
          onChange={(e) => setTarget(e.target.value)}
        >
          <option value="">A new template</option>
          {templates.map((t) => (
            <option key={t.id} value={t.id}>
              {t.title} (now version {t.version})
            </option>
          ))}
        </select>
      </Field>
      {template && replacing && (
        <label className="flex items-start gap-2 text-sm">
          <Checkbox
            className="mt-0.5"
            checked={confirmed === replacing}
            onCheckedChange={(checked) => setConfirmed(checked === true ? replacing : null)}
          />
          <span>
            Replace version {template.version}, which this dashboard is not based on. Changes made there will not be in
            the new version.
          </span>
        </label>
      )}
    </FormDialog>
  )
}

export function HistoryDialog({ dashboard, onClose }: { dashboard: Dashboard; onClose: () => void }) {
  const org = useOrg()
  const client = useQueryClient()
  const versions = useQuery(dashboardVersionsQuery(org.id, dashboard.id))
  const save = useSaveDashboard(org.id)
  const restorable = dashboard.scope === 'personal' && !dashboard.archived_at

  const restore = async (version: number) => {
    try {
      const old = await client.fetchQuery(dashboardVersionQuery(org.id, dashboard.id, version))
      await save.mutateAsync({
        id: dashboard.id,
        baseVersion: dashboard.version,
        doc: old.doc,
        doc_schema: old.doc_schema,
        message: `Restored version ${version}`,
      })
      toast.success(`Restored version ${version}`)
      onClose()
    } catch (error) {
      toast.error('Could not restore that version', { description: errorMessage(error) })
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Version history</DialogTitle>
          <DialogDescription>
            {restorable
              ? 'Restoring saves the old layout as a new version, so nothing is lost.'
              : 'Every version of this dashboard.'}
          </DialogDescription>
        </DialogHeader>
        <FormError error={versions.error} />
        <ul className="max-h-80 divide-y overflow-y-auto rounded-md border">
          {(versions.data ?? []).map((v) => (
            <li key={v.version} className="flex items-center gap-3 px-3 py-2 text-sm">
              <span className="font-mono text-xs text-muted-foreground">v{v.version}</span>
              <span className="min-w-0 flex-1">
                <span className="block truncate">{v.message || 'Saved'}</span>
                <span className="block text-xs text-muted-foreground">{new Date(v.created_at).toLocaleString()}</span>
              </span>
              {v.version === dashboard.version ? (
                <span className="text-xs text-muted-foreground">Current</span>
              ) : (
                restorable && (
                  <Button variant="outline" size="xs" disabled={save.isPending} onClick={() => void restore(v.version)}>
                    Restore
                  </Button>
                )
              )}
            </li>
          ))}
        </ul>
      </DialogContent>
    </Dialog>
  )
}

export function SavedViewsMenu({ dashboardID }: { dashboardID: string | undefined }) {
  const org = useOrg()
  const store = useViewStore()
  const [naming, setNaming] = useState(false)
  const { data = [] } = useQuery(savedViewsQuery(org.id))
  const remove = useDeleteSavedView(org.id)
  const views = data.filter((v) => !v.dashboard_id || v.dashboard_id === dashboardID)

  const open = (raw: unknown) => {
    const state = parseViewState(raw, Date.now() * 1000)
    if (state) store.dispatch({ type: 'restore', state })
    else toast.error('This saved view cannot be opened')
  }

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="outline" size="sm">
            <Bookmark />
            Saved views
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="max-h-96 w-64 overflow-y-auto">
          {views.map((v) => (
            <div key={v.id} className="flex items-center">
              <DropdownMenuItem className="min-w-0 flex-1" onSelect={() => open(v.state)}>
                <span className="truncate">{v.name}</span>
              </DropdownMenuItem>
              <DropdownMenuItem
                aria-label={`Delete ${v.name}`}
                onSelect={(e) => {
                  e.preventDefault()
                  remove.mutate(v.id, {
                    onError: (error) => toast.error('Could not delete the view', { description: errorMessage(error) }),
                  })
                }}
              >
                <Trash2 />
              </DropdownMenuItem>
            </div>
          ))}
          {views.length > 0 && <DropdownMenuSeparator />}
          <DropdownMenuItem onSelect={() => setNaming(true)}>Save this view…</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {naming && <SaveViewDialog dashboardID={dashboardID} onClose={() => setNaming(false)} />}
    </>
  )
}

function SaveViewDialog({ dashboardID, onClose }: { dashboardID: string | undefined; onClose: () => void }) {
  const org = useOrg()
  const store = useViewStore()
  const create = useCreateSavedView(org.id)
  const [name, setName] = useState('')
  const [scoped, setScoped] = useState(false)
  return (
    <FormDialog
      title="Save this view"
      description="Keeps the zoom, the selection and the laps being compared. Only you can see it."
      submit="Save view"
      pending={create.isPending || !name.trim()}
      error={create.error}
      onClose={onClose}
      onSubmit={() =>
        create.mutate(
          { name, state: store.getState(), ...(scoped && dashboardID && { dashboard_id: dashboardID }) },
          { onSuccess: onClose },
        )
      }
    >
      <Field label="Name">
        <Input autoFocus required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      {dashboardID && (
        <label className="flex items-center gap-2 text-sm">
          <Checkbox checked={scoped} onCheckedChange={(checked) => setScoped(checked === true)} />
          Only show it on this dashboard
        </label>
      )}
    </FormDialog>
  )
}
