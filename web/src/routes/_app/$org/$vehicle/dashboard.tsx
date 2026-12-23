import { useQuery } from '@tanstack/react-query'
import { createFileRoute, useBlocker, useNavigate, useRouter } from '@tanstack/react-router'
import { MoreHorizontal, Pencil, Share2 } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { toast } from 'sonner'
import { Field } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { Panel } from '@/components/hud/panel'
import { Button } from '@/components/ui/button'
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
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { DOC_SCHEMA, parseDocument, parseFile, toFile, type DashboardDocument } from '@/dashboard/doc'
import { AddWidgetMenu, JSONDialog, SettingsDialog } from '@/dashboard/editor'
import { DashboardGrid, DashboardRuntime } from '@/dashboard/host'
import { settle } from '@/dashboard/layout'
import { DashboardPicker, FormDialog, HistoryDialog, PublishDialog, SavedViewsMenu } from '@/dashboard/library'
import { mockSession, mockSource } from '@/dashboard/mock-source'
import { presetKey, PRESETS } from '@/dashboard/presets'
import { useViewStore, ViewStore } from '@/dashboard/store'
import { useViewShortcuts } from '@/dashboard/shortcuts'
import { LapStrip, ViewToolbar } from '@/dashboard/toolbar'
import { initialState, isWholeSession, parseViewState } from '@/dashboard/view'
import { inspectDocument } from '@/dashboard/widget'
import { registry } from '@/dashboard/widgets/registry'
import { useAccess, useOrg } from '@/hooks/use-org'
import { useCurrentVehicle } from '@/hooks/use-vehicle'
import { errorMessage } from '@/lib/api'
import {
  dashboardQuery,
  dashboardsQuery,
  dashboardVersionQuery,
  meQuery,
  shareLinkQuery,
  useCreateDashboard,
  useCreateShareLink,
  useRenameDashboard,
  useSaveDashboard,
  useSetDashboardArchived,
  type Dashboard,
} from '@/lib/core'
import { download } from '@/lib/download'
import { slugify } from '@/lib/format'

// view is the zoom, selection and laps as JSON, so a reload or a pasted
// address opens the same thing. parseViewState checks it.
type Search = { dashboard?: string; share?: string; view?: unknown }

export const Route = createFileRoute('/_app/$org/$vehicle/dashboard')({
  validateSearch: (search: Record<string, unknown>): Search => ({
    dashboard: typeof search.dashboard === 'string' ? search.dashboard : undefined,
    share: typeof search.share === 'string' ? search.share : undefined,
    view: search.view,
  }),
  component: DashboardPage,
})

const nowMicros = () => Date.now() * 1000

const createStore = (view: unknown) =>
  new ViewStore(parseViewState(view, nowMicros()) ?? initialState(mockSession, nowMicros()))

// What is on screen. saved is missing for built-in dashboards and share links,
// which become a personal dashboard when saved.
type Opened = { key: string; title: string; document: DashboardDocument; saved?: Dashboard }

function DashboardPage() {
  const org = useOrg()
  const vehicle = useCurrentVehicle()
  const navigate = useNavigate()
  // Selected one by one, so writing the view to the address renders nothing here.
  const dashboardParam = Route.useSearch({ select: (s) => s.dashboard })
  const share = Route.useSearch({ select: (s) => s.share })
  const router = useRouter()
  const [store] = useState(() => createStore((router.state.location.search as Search).view))
  useEffect(() => () => store.dispose(), [store])

  const list = useQuery(dashboardsQuery(org.id))
  const dashboards = list.data ?? []
  const active = dashboards.filter((d) => !d.archived_at)
  const fallback = active.find((d) => d.scope === 'personal') ?? active[0]
  const settled = !list.isPending
  const chosen = share
    ? undefined
    : (dashboardParam ?? (settled ? (fallback?.id ?? presetKey(PRESETS[0].id)) : undefined))
  const preset = PRESETS.find((p) => presetKey(p.id) === chosen)
  const saved = useQuery({ ...dashboardQuery(org.id, chosen ?? ''), enabled: chosen !== undefined && !preset })
  const link = useQuery({ ...shareLinkQuery(org.id, share ?? ''), enabled: share !== undefined })

  // Names the dashboard that was picked by default, so a shared address opens
  // the same one and a list that reorders cannot swap it mid-edit.
  useEffect(() => {
    if (share || dashboardParam || !chosen) return
    void navigate({ to: '.', search: (prev) => ({ ...prev, dashboard: chosen }), replace: true, ignoreBlocker: true })
  }, [share, dashboardParam, chosen, navigate])

  useViewInAddress(store, share, link.data?.state)

  const { opened, error } = useMemo((): { opened?: Opened; error?: string } => {
    if (preset) return { opened: { key: chosen!, title: preset.name, document: preset.document } }
    const source = share ? link : saved
    // A failed refresh keeps what is already open, and any edits to it.
    if (!source.data) return source.error ? { error: errorMessage(source.error) } : {}
    try {
      const { title, doc, doc_schema } = source.data
      const document = parseDocument(doc, doc_schema)
      return { opened: { key: source.data.id, title, document, saved: share ? undefined : saved.data } }
    } catch (e) {
      return { error: e instanceof Error ? e.message : String(e) }
    }
    // eslint-disable-next-line react/exhaustive-deps
  }, [preset, chosen, share, link.data, link.error, saved.data, saved.error])

  return (
    <DashboardRuntime store={store} source={mockSource} registry={registry} vehicleID={vehicle.id}>
      <PageHeader title="Dashboard" scope="vehicle">
        <LapStrip />
      </PageHeader>
      <div className="space-y-4 p-4 md:p-6">
        {opened ? (
          <Workspace key={opened.key} opened={opened} dashboards={dashboards} chosen={chosen} />
        ) : (
          <>
            <DashboardPicker dashboards={dashboards} chosen={chosen} title="Dashboard" />
            {error && (
              <Panel title="This dashboard cannot be opened">
                <p className="text-sm text-muted-foreground">{error}</p>
              </Panel>
            )}
          </>
        )}
      </div>
    </DashboardRuntime>
  )
}

// Keeps the address and the view the same in both directions: the address
// follows the view once it stops changing, and Back, Forward or a link to
// another view moves the store.
function useViewInAddress(store: ViewStore, share: string | undefined, linkState: unknown) {
  const router = useRouter()
  const navigate = useNavigate()
  const link = useRef({ share, linkState })
  useEffect(() => {
    link.current = { share, linkState }
  })
  // The view the address and the store last agreed on.
  const agreed = useRef<string | undefined>(undefined)
  const pinned = useRef<string | undefined>(undefined)

  const follow = useCallback(
    (state: unknown, fallback: string) => {
      const parsed = parseViewState(state, nowMicros())
      if (!parsed) toast.error(fallback)
      store.dispatch(parsed ? { type: 'restore', state: parsed } : { type: 'reset' })
    },
    [store],
  )

  // Without a view in the address, a share link shows the view it was made with.
  useEffect(() => {
    if (!share || !linkState || pinned.current === share) return
    pinned.current = share
    if ((router.state.location.search as Search).view) return
    follow(linkState, 'The linked view cannot be opened, showing the whole session')
  }, [share, linkState, router, follow])

  useEffect(() => {
    agreed.current = JSON.stringify((router.state.location.search as Search).view)
    return router.subscribe('onResolved', ({ toLocation, fromLocation }) => {
      if (toLocation.pathname !== fromLocation?.pathname) return
      const { view } = toLocation.search as Search
      const text = JSON.stringify(view)
      if (text === agreed.current) return
      agreed.current = text
      if (view) follow(view, 'That view cannot be opened, showing the whole session')
      else if (link.current.share && link.current.linkState)
        follow(link.current.linkState, 'The linked view cannot be opened, showing the whole session')
      else store.dispatch({ type: 'reset' })
    })
  }, [router, store, follow])

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined
    const write = () => {
      // Never overrides a page change that is still loading.
      if (router.state.status === 'pending') {
        timer = setTimeout(write, 100)
        return
      }
      const state = store.getState()
      // On a share link an empty address means the link's own view.
      const view = isWholeSession(state, nowMicros()) && !link.current.share ? undefined : state
      const text = JSON.stringify(view)
      if (text === agreed.current) return
      agreed.current = text
      void navigate({ to: '.', search: (prev) => ({ ...prev, view }), replace: true, resetScroll: false })
    }
    const stop = store.subscribe(() => {
      clearTimeout(timer)
      timer = setTimeout(write, 400)
    })
    return () => {
      clearTimeout(timer)
      stop()
    }
  }, [store, navigate, router])
}

type Draft = { document: DashboardDocument; baseVersion: number }
type OpenDialog = 'json' | 'publish' | 'history' | 'rename' | { settings: string }

function Workspace({
  opened,
  dashboards,
  chosen,
}: {
  opened: Opened
  dashboards: Dashboard[]
  chosen: string | undefined
}) {
  const org = useOrg()
  const access = useAccess(org.id)
  const me = useQuery(meQuery).data
  const navigate = useNavigate()
  const [draft, setDraft] = useState<Draft | null>(null)
  const [dialog, setDialog] = useState<OpenDialog | null>(null)
  const create = useCreateDashboard(org.id)
  const save = useSaveDashboard(org.id)
  const archive = useSetDashboardArchived(org.id)
  const file = useRef<HTMLInputElement>(null)

  const { saved } = opened
  const document = draft?.document ?? opened.document
  const dirty = draft !== null && draft.document !== opened.document
  const personal = saved?.scope === 'personal'
  const mayManage = (d: Dashboard) =>
    d.scope === 'personal' || access.can('templates.manage') || (me !== undefined && d.created_by === me.entity_id)
  const templates = dashboards.filter((d) => d.scope === 'template' && !d.archived_at)
  const origin = personal ? templates.find((t) => t.id === saved.forked_from) : undefined
  const newer = origin && origin.version > (saved?.forked_from_version ?? 0) ? origin : undefined

  const show = (id: string) =>
    navigate({ to: '.', search: (prev) => ({ ...prev, dashboard: id, share: undefined }), ignoreBlocker: true })
  const failed = (title: string) => (error: unknown) => {
    toast.error(title, { description: errorMessage(error) })
  }

  const edit = () => {
    if (!saved?.archived_at) setDraft({ document: opened.document, baseVersion: saved?.version ?? 0 })
  }
  const change = (next: DashboardDocument) => setDraft((d) => d && { ...d, document: next })

  const saveDraft = () => {
    if (personal && !dirty) return setDraft(null)
    const input = { doc: document, doc_schema: DOC_SCHEMA }
    const options = {
      onSuccess: (result: Dashboard) => {
        setDraft(null)
        if (result.id === saved?.id) return
        toast.success(
          saved?.scope === 'template' ? 'Saved as your copy' : `${result.title} is now one of your dashboards`,
        )
        void show(result.id)
      },
      onError: failed('Could not save the dashboard'),
    }
    if (saved) save.mutate({ ...input, id: saved.id, baseVersion: draft?.baseVersion ?? saved.version }, options)
    else create.mutate({ ...input, title: opened.title }, options)
  }

  const setArchived = (id: string, archived: boolean) =>
    archive.mutate(
      { id, archived },
      {
        onSuccess: (d) =>
          archived
            ? toast.success(`${d.title} is archived`, {
                action: { label: 'Undo', onClick: () => setArchived(id, false) },
              })
            : toast.success(`${d.title} is back`),
        onError: failed(archived ? 'Could not archive the dashboard' : 'Could not unarchive the dashboard'),
      },
    )

  const importFile = async (picked: File | undefined) => {
    if (!picked) return
    try {
      const imported = parseFile(await picked.text())
      const { unknown, invalid } = inspectDocument(imported.document, registry)
      if (invalid.length) throw new Error(invalid[0])
      const doc = { ...imported.document, widgets: settle(imported.document.widgets) }
      const created = await create.mutateAsync({ title: imported.title, doc, doc_schema: DOC_SCHEMA })
      if (unknown.length) {
        toast.warning(`Imported ${created.title} with widgets missing here`, { description: unknown.join(', ') })
      } else toast.success(`Imported ${created.title}`)
      await navigate({ to: '.', search: (prev) => ({ ...prev, dashboard: created.id, share: undefined }) })
    } catch (error) {
      const known = error instanceof Error && !('status' in error)
      toast.error('Could not import the dashboard', { description: known ? error.message : errorMessage(error) })
    }
  }

  const takeUpdate = useTakeTemplateUpdate(saved, newer)

  useViewShortcuts(() => (draft ? !dirty && !saving && setDraft(null) : edit()))
  const blocker = useBlocker({
    shouldBlockFn: ({ current, next }) => {
      const [a, b] = [current.search as Search, next.search as Search]
      return dirty && (current.pathname !== next.pathname || a.dashboard !== b.dashboard || a.share !== b.share)
    },
    enableBeforeUnload: () => dirty,
    withResolver: true,
  })

  const settings = typeof dialog === 'object' && dialog ? document.widgets.find((w) => w.key === dialog.settings) : null
  const saving = create.isPending || save.isPending

  return (
    <>
      <div className="flex flex-wrap items-center gap-2">
        <DashboardPicker dashboards={dashboards} chosen={chosen} title={opened.title} />
        {saved?.archived_at && <Note>Archived</Note>}
        {!saved && !preset(chosen) && <Note>Shared with you</Note>}
        {saved?.scope === 'template' && <Note>Template</Note>}
        <SavedViewsMenu dashboardID={saved?.id} />
        <div className="ml-auto flex flex-wrap items-center gap-2">
          {newer && !draft && (
            <Button variant="outline" size="sm" disabled={takeUpdate.isPending} onClick={() => takeUpdate.mutate()}>
              Update to version {newer.version} of {newer.title}
            </Button>
          )}
          {draft ? (
            <>
              <AddWidgetMenu document={document} disabled={saving} onAdd={change} />
              <Button variant="outline" size="sm" disabled={saving} onClick={() => setDialog('json')}>
                JSON
              </Button>
              <Button variant="outline" size="sm" disabled={saving} onClick={() => setDraft(null)}>
                {dirty ? 'Discard' : 'Cancel'}
              </Button>
              <Button size="sm" disabled={saving} onClick={saveDraft}>
                {personal ? 'Save' : 'Save as my dashboard'}
              </Button>
            </>
          ) : (
            <>
              <ShareButton saved={saved} />
              {!saved?.archived_at && (
                <Button variant="outline" size="sm" onClick={edit}>
                  <Pencil />
                  Edit
                </Button>
              )}
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant="outline" size="icon-sm" aria-label="More actions">
                    <MoreHorizontal />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="w-52">
                  {!saved && <DropdownMenuItem onSelect={saveDraft}>Save as my dashboard</DropdownMenuItem>}
                  {personal && !saved.archived_at && (
                    <DropdownMenuItem onSelect={() => setDialog('publish')}>Publish as a template…</DropdownMenuItem>
                  )}
                  {saved && mayManage(saved) && (
                    <DropdownMenuItem onSelect={() => setDialog('rename')}>Rename…</DropdownMenuItem>
                  )}
                  {saved && <DropdownMenuItem onSelect={() => setDialog('history')}>Version history</DropdownMenuItem>}
                  <DropdownMenuSeparator />
                  <DropdownMenuItem onSelect={() => file.current?.click()}>Import a file…</DropdownMenuItem>
                  <DropdownMenuItem
                    onSelect={() =>
                      download(
                        `${slugify(opened.title) || 'dashboard'}.mapache.json`,
                        toFile(opened.title, opened.document),
                        'application/json',
                      )
                    }
                  >
                    Export to a file
                  </DropdownMenuItem>
                  {saved && mayManage(saved) && (
                    <>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem onSelect={() => setArchived(saved.id, !saved.archived_at)}>
                        {saved.archived_at ? 'Unarchive' : 'Archive'}
                      </DropdownMenuItem>
                    </>
                  )}
                </DropdownMenuContent>
              </DropdownMenu>
            </>
          )}
        </div>
        <input
          ref={file}
          type="file"
          accept=".json,application/json"
          className="hidden"
          aria-label="Dashboard file"
          onChange={(e) => {
            void importFile(e.target.files?.[0])
            e.target.value = ''
          }}
        />
      </div>

      <ViewToolbar />

      {document.widgets.length === 0 && (
        <Panel title="No widgets yet">
          <p className="text-sm text-muted-foreground">
            {draft ? 'Add a widget to get started.' : 'Edit this dashboard to add some.'}
          </p>
        </Panel>
      )}
      {/* A save sends the layout as it is now, so nothing may change until it lands. */}
      <div inert={draft !== null && saving}>
        <DashboardGrid
          document={document}
          onChange={draft ? change : undefined}
          onSettings={(key) => setDialog({ settings: key })}
        />
      </div>

      {settings && (
        <SettingsDialog
          key={settings.key}
          placement={settings}
          onClose={() => setDialog(null)}
          onSave={(params) => {
            change({ widgets: document.widgets.map((w) => (w.key === settings.key ? { ...w, params } : w)) })
            setDialog(null)
          }}
        />
      )}
      {dialog === 'json' && (
        <JSONDialog
          document={document}
          onClose={() => setDialog(null)}
          onApply={(next) => {
            change(next)
            setDialog(null)
          }}
        />
      )}
      {dialog === 'publish' && saved && (
        <PublishDialog dashboard={saved} templates={templates.filter(mayManage)} onClose={() => setDialog(null)} />
      )}
      {dialog === 'history' && saved && <HistoryDialog dashboard={saved} onClose={() => setDialog(null)} />}
      {dialog === 'rename' && saved && <RenameDialog dashboard={saved} onClose={() => setDialog(null)} />}
      {blocker.status === 'blocked' && (
        <Dialog open onOpenChange={(open) => !open && blocker.reset()}>
          <DialogContent className="sm:max-w-md">
            <DialogHeader>
              <DialogTitle>Discard your changes?</DialogTitle>
              <DialogDescription>The changes to {opened.title} are not saved yet.</DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" onClick={blocker.reset}>
                Keep editing
              </Button>
              <Button variant="destructive" onClick={blocker.proceed}>
                Discard
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </>
  )
}

const preset = (chosen: string | undefined) => PRESETS.some((p) => presetKey(p.id) === chosen)

function Note({ children }: { children: ReactNode }) {
  return <span className="text-xs text-muted-foreground">{children}</span>
}

// Replaces a copy's layout with the template's newer version. The old layout
// stays in the copy's history.
function useTakeTemplateUpdate(saved: Dashboard | undefined, template: Dashboard | undefined) {
  const org = useOrg()
  const save = useSaveDashboard(org.id)
  const latest = useQuery({
    ...dashboardVersionQuery(org.id, template?.id ?? '', template?.version ?? 0),
    enabled: false,
  })
  const mutate = async () => {
    if (!saved || !template) return
    try {
      const { data } = await latest.refetch({ throwOnError: true })
      await save.mutateAsync({
        id: saved.id,
        baseVersion: saved.version,
        doc: data!.doc,
        doc_schema: data!.doc_schema,
        message: `Updated to version ${template.version} of ${template.title}`,
        forked_from_version: template.version,
      })
      toast.success(`Now matches version ${template.version} of ${template.title}`, {
        description: 'Your previous layout is in the version history.',
      })
    } catch (error) {
      toast.error('Could not update the dashboard', { description: errorMessage(error) })
    }
  }
  return { mutate: () => void mutate(), isPending: save.isPending || latest.isFetching }
}

function RenameDialog({ dashboard, onClose }: { dashboard: Dashboard; onClose: () => void }) {
  const org = useOrg()
  const rename = useRenameDashboard(org.id)
  const [title, setTitle] = useState(dashboard.title)
  return (
    <FormDialog
      title="Rename dashboard"
      description="The new name shows everywhere this dashboard is listed."
      submit="Rename"
      pending={rename.isPending || !title.trim()}
      error={rename.error}
      onClose={onClose}
      onSubmit={() => rename.mutate({ id: dashboard.id, title }, { onSuccess: onClose })}
    >
      <Field label="Name">
        <Input autoFocus required maxLength={100} value={title} onChange={(e) => setTitle(e.target.value)} />
      </Field>
    </FormDialog>
  )
}

// A saved dashboard is shared through a link that pins its version, since
// teammates cannot open a personal one. The address is enough for the rest.
function ShareButton({ saved }: { saved: Dashboard | undefined }) {
  const org = useOrg()
  const store = useViewStore()
  const create = useCreateShareLink(org.id)
  const share = async () => {
    try {
      const url = new URL(window.location.href)
      if (saved) {
        const link = await create.mutateAsync({ id: saved.id, version: saved.version, state: store.getState() })
        url.search = new URLSearchParams({ share: link.id }).toString()
      }
      await copy(url.toString())
    } catch (error) {
      toast.error('Could not create a link', { description: errorMessage(error) })
    }
  }
  return (
    <Button variant="outline" size="sm" disabled={create.isPending} onClick={() => void share()}>
      <Share2 />
      Share
    </Button>
  )
}

async function copy(url: string) {
  try {
    await navigator.clipboard.writeText(url)
    toast.success('Link copied', { description: 'Anyone in the organization can open it.' })
  } catch {
    toast.message('Copy this link', { description: url, duration: 20_000 })
  }
}
