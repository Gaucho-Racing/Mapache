import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Archive, ArchiveRestore, Ellipsis, LayoutDashboard, Pencil, Plus } from 'lucide-react'
import { useState } from 'react'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { NewDashboardDialog, RenameDashboardDialog } from '@/components/dashboard/dashboard-dialogs'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { useAccess, useOrg } from '@/hooks/use-org'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { displayName, meQuery, membersQuery } from '@/lib/core'
import { canManage, dashboardsQuery, loadDraft, useSetDashboardArchived, type DashboardSummary } from '@/lib/dashboards'
import { formatAgo } from '@/lib/format'

export const Route = createFileRoute('/_app/$org/$vehicle/dashboards/')({
  component: Dashboards,
})

function Dashboards() {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const navigate = useNavigate()
  const access = useAccess(org.id)
  const me = useQuery(meQuery).data?.entity_id
  const dashboards = useQuery(dashboardsQuery(org.id))
  const members = useQuery(membersQuery(org.id))
  const archive = useSetDashboardArchived(org.id)
  const [creating, setCreating] = useState(false)
  const [renaming, setRenaming] = useState<DashboardSummary | null>(null)
  const [archiving, setArchiving] = useState<DashboardSummary | null>(null)
  const [showArchived, setShowArchived] = useState(false)

  const list = dashboards.data ?? []
  const active = list.filter((d) => !d.archived_at)
  const mine = active.filter((d) => d.scope === 'personal')
  const templates = active.filter((d) => d.scope === 'template')
  const archived = list.filter((d) => d.archived_at)
  const byID = new Map(list.map((d) => [d.id, d]))
  const authorOf = (id: string | null) => {
    if (id === me) return 'you'
    const m = members.data?.find((x) => x.entity_id === id)
    return m ? displayName(m) : null
  }
  const manageable = (d: DashboardSummary) => canManage(d, me, access.can('templates.manage'))

  const row = (d: DashboardSummary) => (
    <DashboardRow
      key={d.id}
      dashboard={d}
      source={d.forked_from ? byID.get(d.forked_from) : undefined}
      author={d.scope === 'template' ? authorOf(d.created_by) : null}
      manage={manageable(d)}
      onRename={() => setRenaming(d)}
      onArchive={() => setArchiving(d)}
      onUnarchive={() => archive.mutate({ id: d.id, archived: false })}
    />
  )

  return (
    <>
      <PageHeader title="Dashboards" scope="vehicle">
        <Button size="sm" onClick={() => setCreating(true)}>
          <Plus />
          New dashboard
        </Button>
      </PageHeader>

      {dashboards.isPending ? null : dashboards.error ? (
        <FormError error={dashboards.error} className="p-4 md:p-6" />
      ) : active.length === 0 && archived.length === 0 ? (
        <div className="flex flex-col items-center gap-3 px-4 py-24 text-center">
          <span className="flex size-10 items-center justify-center rounded-lg border bg-panel text-muted-foreground">
            <LayoutDashboard className="size-4" />
          </span>
          <h2 className="font-medium">No dashboards yet</h2>
          <p className="max-w-sm text-sm text-muted-foreground">
            Lay out charts, maps, video and readouts from your signals. Dashboards work on every vehicle in {org.name}.
          </p>
          <Button size="sm" onClick={() => setCreating(true)}>
            <Plus />
            New dashboard
          </Button>
        </div>
      ) : (
        <div className="mx-auto max-w-4xl space-y-8 p-4 md:p-6">
          <FormError error={archive.error} />
          <Section title="Your dashboards" description="Only you can see these.">
            {mine.length ? mine.map(row) : <EmptyRow>Dashboards you create or copy appear here.</EmptyRow>}
          </Section>
          <Section
            title="Templates"
            description="Shared with everyone in the organization. Editing one saves your own copy."
          >
            {templates.length ? (
              templates.map(row)
            ) : (
              <EmptyRow>Publish one of your dashboards as a template to share it.</EmptyRow>
            )}
          </Section>
          {archived.length > 0 && (
            <div className="space-y-3">
              <button
                type="button"
                className="text-sm text-hud hover:underline"
                onClick={() => setShowArchived((v) => !v)}
              >
                {showArchived ? 'Hide archived' : `Show archived (${archived.length})`}
              </button>
              {showArchived && (
                <ul className="divide-y overflow-hidden rounded-xl border bg-panel">{archived.map(row)}</ul>
              )}
            </div>
          )}
        </div>
      )}

      <NewDashboardDialog
        open={creating}
        onOpenChange={setCreating}
        onCreated={(d) => {
          setCreating(false)
          void navigate({
            to: '/$org/$vehicle/dashboards/$dashboard',
            params: { org: org.slug, vehicle: vehicle.slug, dashboard: d.id },
          })
        }}
      />
      <RenameDashboardDialog dashboard={renaming} onOpenChange={(o) => !o && setRenaming(null)} />
      <ConfirmDialog
        open={archiving !== null}
        onOpenChange={(o) => !o && setArchiving(null)}
        title={`Archive ${archiving?.title}?`}
        description={
          archiving?.scope === 'template'
            ? "It leaves everyone's dashboard list and can't be edited. Copies people made are kept, and you can unarchive it later."
            : "It moves to the archived section and can't be edited. You can unarchive it later."
        }
        action="Archive"
        onConfirm={() => archive.mutateAsync({ id: archiving!.id, archived: true })}
      />
    </>
  )
}

function Section({ title, description, children }: { title: string; description: string; children: React.ReactNode }) {
  return (
    <section className="space-y-3">
      <div>
        <h2 className="text-sm font-medium">{title}</h2>
        <p className="text-sm text-muted-foreground">{description}</p>
      </div>
      <ul className="divide-y overflow-hidden rounded-xl border bg-panel">{children}</ul>
    </section>
  )
}

function EmptyRow({ children }: { children: React.ReactNode }) {
  return <li className="px-4 py-3 text-sm text-muted-foreground">{children}</li>
}

function DashboardRow({
  dashboard: d,
  source,
  author,
  manage,
  onRename,
  onArchive,
  onUnarchive,
}: {
  dashboard: DashboardSummary
  source?: DashboardSummary
  author: string | null
  manage: boolean
  onRename: () => void
  onArchive: () => void
  onUnarchive: () => void
}) {
  const unsaved = loadDraft(d.id) !== null
  const meta = [
    author && `Published by ${author}`,
    source && `From ${source.title}`,
    `Updated ${formatAgo(d.updated_at)}`,
    `v${d.version}`,
  ].filter(Boolean)

  return (
    <li className="group relative flex items-center gap-3 px-4 py-3 hover:bg-panel-raised">
      <LayoutDashboard className="size-4 shrink-0 text-muted-foreground" />
      <div className="min-w-0 flex-1">
        <Link
          to="/$org/$vehicle/dashboards/$dashboard"
          from="/$org/$vehicle/dashboards/"
          params={(prev) => ({ ...prev, dashboard: d.id })}
          className="block truncate text-sm font-medium after:absolute after:inset-0"
        >
          {d.title}
        </Link>
        <p className="truncate text-xs text-muted-foreground">{meta.join(' · ')}</p>
      </div>
      {unsaved && <span className="shrink-0 text-xs font-medium text-hud">Unsaved changes</span>}
      {manage && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon" className="relative size-8" aria-label={`${d.title} options`}>
              <Ellipsis />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-44">
            {d.archived_at ? (
              <DropdownMenuItem onSelect={onUnarchive}>
                <ArchiveRestore />
                Unarchive
              </DropdownMenuItem>
            ) : (
              <>
                <DropdownMenuItem onSelect={onRename}>
                  <Pencil />
                  Rename
                </DropdownMenuItem>
                <DropdownMenuItem variant="destructive" onSelect={onArchive}>
                  <Archive />
                  Archive
                </DropdownMenuItem>
              </>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </li>
  )
}
