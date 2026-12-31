import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import {
  Archive,
  ArchiveRestore,
  Copy,
  Ellipsis,
  LayoutDashboard,
  LayoutGrid,
  List,
  Lock,
  Pencil,
  Plus,
  UserPen,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { SearchInput } from '@/components/app/filters'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import {
  EditingAccessDialog,
  NewDashboardDialog,
  RenameDashboardDialog,
} from '@/components/dashboard/dashboard-dialogs'
import { LayoutPreview } from '@/components/dashboard/layout-preview'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Segmented } from '@/components/ui/segmented'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useAccess, useOrg } from '@/hooks/use-org'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { displayName, meQuery, membersQuery } from '@/lib/core'
import {
  canCreateDashboards,
  canManageEditing,
  dashboardsQuery,
  lastDashboard,
  loadDraft,
  useSetDashboardArchived,
  widgetsOf,
  type Dashboard,
} from '@/lib/dashboards'
import { formatAgo } from '@/lib/format'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/_app/$org/$vehicle/dashboards/')({
  component: Dashboards,
})

type Show = 'active' | 'archived'
type View = 'gallery' | 'list'

const viewKey = 'mapache.dashboards.view'
const storedView = (): View => (localStorage.getItem(viewKey) === 'list' ? 'list' : 'gallery')

function Dashboards() {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const navigate = useNavigate()
  const access = useAccess(org.id)
  const creatable = canCreateDashboards(access.can)
  const me = useQuery(meQuery).data?.entity_id
  const dashboards = useQuery(dashboardsQuery(org.id))
  const members = useQuery(membersQuery(org.id))
  const archive = useSetDashboardArchived(org.id)
  const [creating, setCreating] = useState(false)
  const [copying, setCopying] = useState<Dashboard | null>(null)
  const [renaming, setRenaming] = useState<Dashboard | null>(null)
  const [archiving, setArchiving] = useState<Dashboard | null>(null)
  const [sharing, setSharing] = useState<Dashboard | null>(null)
  const [show, setShow] = useState<Show>('active')
  const [query, setQuery] = useState('')
  const [view, setView] = useState<View>(storedView)
  const changeView = (v: View) => {
    setView(v)
    localStorage.setItem(viewKey, v)
  }

  const all = useMemo(() => dashboards.data ?? [], [dashboards.data])
  const archivedCount = all.filter((d) => d.archived_at).length
  const last = lastDashboard(org.id)
  const shown = all.filter(
    (d) =>
      (show === 'archived') === (d.archived_at !== null) && d.title.toLowerCase().includes(query.trim().toLowerCase()),
  )
  const nameOf = (id: string | null) => {
    if (id && id === me) return 'you'
    const m = members.data?.find((x) => x.entity_id === id)
    return m ? displayName(m) : null
  }
  const itemProps = (d: Dashboard): ItemProps => ({
    dashboard: d,
    last: d.id === last,
    editedBy: nameOf(d.updated_by),
    manageable: canManageEditing(d, me, access.can),
    creatable,
    onRename: () => setRenaming(d),
    onDuplicate: () => setCopying(d),
    onEditing: () => setSharing(d),
    onArchive: () => setArchiving(d),
    onUnarchive: () => archive.mutate({ id: d.id, archived: false }),
  })
  const openDashboard = (d: Dashboard) =>
    void navigate({
      to: '/$org/$vehicle/dashboards/$dashboard',
      params: { org: org.slug, vehicle: vehicle.slug, dashboard: d.id },
    })

  return (
    <>
      <PageHeader title="Dashboards" scope="vehicle">
        {creatable && (
          <Button size="sm" onClick={() => setCreating(true)}>
            <Plus />
            New dashboard
          </Button>
        )}
      </PageHeader>

      {dashboards.isPending ? null : dashboards.error ? (
        <FormError error={dashboards.error} className="p-4 md:p-6" />
      ) : all.length === 0 ? (
        <div className="flex flex-col items-center gap-3 px-4 py-24 text-center">
          <span className="flex size-10 items-center justify-center rounded-lg border bg-panel text-muted-foreground">
            <LayoutDashboard className="size-4" />
          </span>
          <h2 className="font-medium">No dashboards yet</h2>
          <p className="max-w-sm text-sm text-muted-foreground">
            Lay out charts, maps, video, and readouts from your signals. Everyone in {org.name} can use them to monitor
            any vehicle.
          </p>
          {creatable && (
            <Button size="sm" onClick={() => setCreating(true)}>
              <Plus />
              New dashboard
            </Button>
          )}
        </div>
      ) : (
        <div className="space-y-4 p-4 md:p-6">
          <div className="flex flex-wrap items-center gap-3">
            <SearchInput
              placeholder="Search dashboards"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              className="w-full sm:w-72"
            />
            {archivedCount > 0 && (
              <Segmented
                label="Show"
                value={show}
                onChange={setShow}
                options={[
                  { value: 'active', label: 'Active' },
                  { value: 'archived', label: `Archived (${archivedCount})` },
                ]}
              />
            )}
            <Segmented
              label="View"
              value={view}
              onChange={changeView}
              className="ml-auto"
              options={[
                { value: 'gallery', label: 'Gallery', icon: LayoutGrid },
                { value: 'list', label: 'List', icon: List },
              ]}
            />
          </div>
          <FormError error={archive.error} />

          {view === 'list' ? (
            shown.length > 0 && (
              <div className="overflow-hidden rounded-xl border bg-panel shadow-xs">
                <Table>
                  <TableHeader>
                    <TableRow className="hover:bg-transparent [&>th]:border-t-0">
                      <TableHead>Name</TableHead>
                      <TableHead className="w-24 text-right">Widgets</TableHead>
                      <TableHead className="w-56">Last edited</TableHead>
                      <TableHead className="w-40">Editing</TableHead>
                      <TableHead className="w-12" />
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {shown.map((d) => (
                      <DashboardRow key={d.id} {...itemProps(d)} />
                    ))}
                  </TableBody>
                </Table>
              </div>
            )
          ) : (
            <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
              {shown.map((d) => (
                <DashboardCard key={d.id} {...itemProps(d)} />
              ))}
              {creatable && show === 'active' && !query && (
                <button
                  type="button"
                  onClick={() => setCreating(true)}
                  className="flex min-h-64 flex-col items-center justify-center gap-3 rounded-xl border border-dashed text-muted-foreground transition-colors outline-none hover:border-border-strong hover:bg-panel hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50"
                >
                  <span className="flex size-10 items-center justify-center rounded-lg border bg-panel">
                    <Plus className="size-4" />
                  </span>
                  <span className="text-sm font-medium">New dashboard</span>
                  <span className="max-w-60 text-center text-xs">Start from the example layout or a blank grid.</span>
                </button>
              )}
            </div>
          )}
          {shown.length === 0 && query && (
            <p className="py-12 text-center text-sm text-muted-foreground">No dashboards match “{query.trim()}”.</p>
          )}
        </div>
      )}

      <NewDashboardDialog
        open={creating || copying !== null}
        onOpenChange={(o) => {
          if (!o) {
            setCreating(false)
            setCopying(null)
          }
        }}
        copy={copying ? { title: copying.title, widgets: widgetsOf(copying.doc) } : undefined}
        onCreated={(d) => {
          setCreating(false)
          setCopying(null)
          openDashboard(d)
        }}
      />
      <RenameDashboardDialog dashboard={renaming} onOpenChange={(o) => !o && setRenaming(null)} />
      <EditingAccessDialog dashboard={sharing} onOpenChange={(o) => !o && setSharing(null)} />
      <ConfirmDialog
        open={archiving !== null}
        onOpenChange={(o) => !o && setArchiving(null)}
        title={`Archive ${archiving?.title}?`}
        description="It moves to the archived dashboards for everyone and can't be edited until it's unarchived."
        action="Archive"
        onConfirm={() => archive.mutateAsync({ id: archiving!.id, archived: true })}
      />
    </>
  )
}

type ItemProps = {
  dashboard: Dashboard
  last: boolean
  editedBy: string | null
  manageable: boolean
  onRename: () => void
  onDuplicate: () => void
  creatable: boolean
  onEditing: () => void
  onArchive: () => void
  onUnarchive: () => void
}

function DashboardCard({ dashboard: d, last, editedBy, ...menu }: ItemProps) {
  const widgets = useMemo(() => widgetsOf(d.doc), [d.doc])
  const archived = d.archived_at !== null
  const unsaved = d.can_edit && !archived && loadDraft(d.id) !== null

  return (
    <article className="group relative flex flex-col overflow-hidden rounded-xl border bg-panel shadow-xs transition-colors focus-within:border-border-strong hover:border-border-strong">
      <div className="relative aspect-[16/10] overflow-hidden border-b bg-background p-3">
        <div
          className={cn(
            'size-full transition-transform duration-300 ease-out group-hover:scale-[1.02]',
            archived && 'opacity-50 grayscale',
          )}
        >
          {widgets.length > 0 ? (
            <LayoutPreview widgets={widgets} />
          ) : (
            <div className="flex size-full flex-col items-center justify-center gap-2 rounded-lg border border-dashed text-xs text-muted-foreground">
              <LayoutDashboard className="size-4" />
              No widgets yet
            </div>
          )}
        </div>
        <div className="pointer-events-none absolute inset-x-0 bottom-0 h-10 bg-gradient-to-t from-background to-transparent" />
        <div className="absolute top-2.5 left-2.5 flex gap-1.5">
          {unsaved && <Badge className="bg-hud/15 text-hud">Unsaved changes</Badge>}
          {last && !unsaved && <Badge className="bg-panel/90 text-muted-foreground">Last opened</Badge>}
        </div>
      </div>

      <div className="flex items-start gap-2 px-4 py-3">
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5">
            <Link
              to="/$org/$vehicle/dashboards/$dashboard"
              from="/$org/$vehicle/dashboards/"
              params={(prev) => ({ ...prev, dashboard: d.id })}
              className="truncate text-sm font-medium outline-none after:absolute after:inset-0"
            >
              {d.title}
            </Link>
            {d.restricted && (
              <Lock className="size-3.5 shrink-0 text-muted-foreground" aria-label="Editing is restricted" />
            )}
          </div>
          <p className="truncate text-xs text-muted-foreground">
            {widgets.length} {widgets.length === 1 ? 'widget' : 'widgets'} · Edited {formatAgo(d.updated_at)}
            {editedBy ? ` by ${editedBy}` : ''}
          </p>
        </div>
        <DashboardMenu
          dashboard={d}
          {...menu}
          className="relative -mr-2 opacity-0 group-focus-within:opacity-100 group-hover:opacity-100 data-[state=open]:opacity-100"
        />
      </div>
    </article>
  )
}

function DashboardRow({ dashboard: d, last, editedBy, ...menu }: ItemProps) {
  const widgets = useMemo(() => widgetsOf(d.doc), [d.doc])
  const archived = d.archived_at !== null
  const unsaved = d.can_edit && !archived && loadDraft(d.id) !== null

  return (
    <TableRow className="group relative">
      <TableCell className="py-2">
        <div className="flex items-center gap-3">
          <div
            className={cn(
              'h-10 w-16 shrink-0 overflow-hidden rounded-md border bg-background p-1',
              archived && 'opacity-50 grayscale',
            )}
          >
            {widgets.length > 0 ? (
              <LayoutPreview widgets={widgets} />
            ) : (
              <div className="flex size-full items-center justify-center text-muted-foreground">
                <LayoutDashboard className="size-3.5" />
              </div>
            )}
          </div>
          <Link
            to="/$org/$vehicle/dashboards/$dashboard"
            from="/$org/$vehicle/dashboards/"
            params={(prev) => ({ ...prev, dashboard: d.id })}
            className="truncate font-medium outline-none after:absolute after:inset-0 focus-visible:underline"
          >
            {d.title}
          </Link>
          {unsaved && <Badge className="bg-hud/15 text-hud">Unsaved changes</Badge>}
          {last && !unsaved && <Badge className="bg-muted text-muted-foreground">Last opened</Badge>}
        </div>
      </TableCell>
      <TableCell className="text-right font-mono text-muted-foreground tabular-nums">{widgets.length}</TableCell>
      <TableCell className="text-muted-foreground">
        {formatAgo(d.updated_at)}
        {editedBy ? ` by ${editedBy}` : ''}
      </TableCell>
      <TableCell className="text-muted-foreground">
        {d.restricted ? (
          <span className="flex items-center gap-1.5">
            <Lock className="size-3.5" />
            {restrictedLabel(d)}
          </span>
        ) : (
          'Anyone'
        )}
      </TableCell>
      <TableCell className="py-2 pr-2 text-right">
        <DashboardMenu
          dashboard={d}
          {...menu}
          className="relative opacity-0 group-focus-within:opacity-100 group-hover:opacity-100 data-[state=open]:opacity-100"
        />
      </TableCell>
    </TableRow>
  )
}

function restrictedLabel(d: Dashboard) {
  const people = d.editors.length + (d.created_by && !d.editors.includes(d.created_by) ? 1 : 0)
  return d.editors.length === 0 ? 'Restricted' : `Restricted · ${people} ${people === 1 ? 'person' : 'people'}`
}

function DashboardMenu({
  dashboard: d,
  manageable,
  onRename,
  onDuplicate,
  creatable,
  onEditing,
  onArchive,
  onUnarchive,
  className,
}: Omit<ItemProps, 'last' | 'editedBy'> & { className?: string }) {
  const archived = d.archived_at !== null
  if (!creatable && !d.can_edit && !manageable) return null
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" className={cn('size-7', className)} aria-label={`${d.title} options`}>
          <Ellipsis />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-48">
        {d.can_edit && !archived && (
          <DropdownMenuItem onSelect={onRename}>
            <Pencil />
            Rename
          </DropdownMenuItem>
        )}
        {creatable && (
          <DropdownMenuItem onSelect={onDuplicate}>
            <Copy />
            Duplicate
          </DropdownMenuItem>
        )}
        {manageable && !archived && (
          <DropdownMenuItem onSelect={onEditing}>
            <UserPen />
            Editing access
          </DropdownMenuItem>
        )}
        {d.can_edit && (
          <>
            <DropdownMenuSeparator />
            {archived ? (
              <DropdownMenuItem onSelect={onUnarchive}>
                <ArchiveRestore />
                Unarchive
              </DropdownMenuItem>
            ) : (
              <DropdownMenuItem variant="destructive" onSelect={onArchive}>
                <Archive />
                Archive
              </DropdownMenuItem>
            )}
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function Badge({ className, children }: { className?: string; children: React.ReactNode }) {
  return (
    <span className={cn('rounded-md px-1.5 py-0.5 text-[11px] font-medium backdrop-blur', className)}>{children}</span>
  )
}
