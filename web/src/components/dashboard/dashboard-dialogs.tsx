import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Field, FormError } from '@/components/app/form'
import { RadioOption } from '@/components/app/radio-option'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { useOrg } from '@/hooks/use-org'
import { useWhileOpen } from '@/hooks/use-while-open'
import { displayName, membersQuery } from '@/lib/core'
import {
  dashboardVersionQuery,
  dashboardVersionsQuery,
  useCreateDashboard,
  useRenameDashboard,
  widgetsOf,
  type Dashboard,
  type DashboardSummary,
} from '@/lib/dashboards'
import { formatAgo } from '@/lib/format'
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
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{shown ? 'Duplicate dashboard' : 'New dashboard'}</DialogTitle>
          <DialogDescription>
            Dashboards work on every vehicle in the organization. Only you see a new one until you publish it as a
            template.
          </DialogDescription>
        </DialogHeader>
        {open && <NewDashboardForm copy={shown} onDone={() => onOpenChange(false)} onCreated={onCreated} />}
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
  const [start, setStart] = useState<Start>(copy ? 'copy' : 'example')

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
        <div role="radiogroup" aria-label="Start from" className="overflow-hidden rounded-lg border">
          <RadioOption selected={start === 'example'} onSelect={() => setStart('example')}>
            <p className="font-medium">Example</p>
            <p className="text-muted-foreground">Speed, map, video, G-forces and phone health from phone signals.</p>
          </RadioOption>
          <RadioOption selected={start === 'blank'} onSelect={() => setStart('blank')}>
            <p className="font-medium">Blank</p>
            <p className="text-muted-foreground">Start with no widgets.</p>
          </RadioOption>
        </div>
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

export function RenameDashboardDialog({
  dashboard,
  onOpenChange,
}: {
  dashboard: DashboardSummary | null
  onOpenChange: (open: boolean) => void
}) {
  const shown = useWhileOpen(dashboard !== null, dashboard)
  return (
    <Dialog open={dashboard !== null} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Rename dashboard</DialogTitle>
          <DialogDescription>
            {shown?.scope === 'template'
              ? 'Everyone in the organization sees the new title.'
              : 'Only you see this dashboard.'}
          </DialogDescription>
        </DialogHeader>
        {shown && <RenameForm key={shown.id} dashboard={shown} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function RenameForm({ dashboard, onDone }: { dashboard: DashboardSummary; onDone: () => void }) {
  const org = useOrg()
  const rename = useRenameDashboard(org.id)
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
  onRestore: (widgets: Widget[], version: number) => void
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
            Restoring a version loads it as unsaved changes. Save to make it the current version.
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
              ) : (
                <Button
                  size="sm"
                  variant="outline"
                  className="h-7"
                  disabled={loading !== null}
                  onClick={() => void restore(v.version)}
                >
                  {loading === v.version ? 'Loading…' : 'Restore'}
                </Button>
              )}
            </li>
          ))}
        </ul>
      </DialogContent>
    </Dialog>
  )
}
