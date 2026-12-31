import { queryOptions, useMutation, useQueryClient } from '@tanstack/react-query'
import { request } from '@/lib/api'
import { gridColumns, normalizeWidget, type Widget } from '@/lib/widgets'

// Every member sees every dashboard. People with dashboards.create can edit
// one unless it is restricted, which leaves it to its creator and its
// editors; dashboards.manage edits any. can_edit is the server's answer for
// the caller.
export type Dashboard = {
  id: string
  org_id: string
  title: string
  restricted: boolean
  editors: string[]
  archived_at: string | null
  archived_by: string | null
  created_by: string | null
  updated_by: string | null
  created_at: string
  updated_at: string
  version: number
  doc: unknown
  doc_schema: number
  message: string
  can_edit: boolean
}

export type DashboardVersion = {
  version: number
  doc_schema: number
  message: string
  created_by: string | null
  created_at: string
}

// A dashboard's document holds only widgets and their queries, never a
// vehicle or time range, so the same dashboard opens on any car.
export type DashboardDoc = { widgets: Widget[] }

export const docSchema = 1

export function widgetsOf(doc: unknown): Widget[] {
  if (!doc || typeof doc !== 'object' || !('widgets' in doc) || !Array.isArray(doc.widgets)) return []
  return (doc.widgets as Widget[]).map((w) => normalizeWidget(w, gridColumns))
}

const base = (orgID: string) => `/core/orgs/${encodeURIComponent(orgID)}/dashboards`

export const dashboardKeys = {
  all: (orgID: string) => ['orgs', orgID, 'dashboards'] as const,
  one: (orgID: string, id: string) => ['orgs', orgID, 'dashboards', id] as const,
  versions: (orgID: string, id: string) => ['orgs', orgID, 'dashboards', id, 'versions'] as const,
  version: (orgID: string, id: string, version: number) =>
    ['orgs', orgID, 'dashboards', id, 'versions', version] as const,
}

export const dashboardsQuery = (orgID: string) =>
  queryOptions({
    queryKey: dashboardKeys.all(orgID),
    queryFn: () => request<Dashboard[]>('GET', base(orgID)),
  })

export const dashboardQuery = (orgID: string, id: string) =>
  queryOptions({
    queryKey: dashboardKeys.one(orgID, id),
    queryFn: () => request<Dashboard>('GET', `${base(orgID)}/${id}`),
    retry: false,
  })

export const dashboardVersionsQuery = (orgID: string, id: string) =>
  queryOptions({
    queryKey: dashboardKeys.versions(orgID, id),
    queryFn: () => request<DashboardVersion[]>('GET', `${base(orgID)}/${id}/versions`),
  })

export const dashboardVersionQuery = (orgID: string, id: string, version: number) =>
  queryOptions({
    queryKey: dashboardKeys.version(orgID, id, version),
    queryFn: () => request<Dashboard>('GET', `${base(orgID)}/${id}/versions/${version}`),
    staleTime: Infinity,
  })

function useDashboardMutation<TInput>(orgID: string, fn: (input: TInput) => Promise<Dashboard>) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: (saved) => client.setQueryData(dashboardKeys.one(orgID, saved.id), saved),
    onSettled: () => client.invalidateQueries({ queryKey: dashboardKeys.all(orgID) }),
  })
}

export function useCreateDashboard(orgID: string) {
  return useDashboardMutation(orgID, ({ title, widgets }: { title: string; widgets: Widget[] }) =>
    request<Dashboard>('POST', base(orgID), { title, doc: { widgets }, doc_schema: docSchema }),
  )
}

export function useSaveDashboard(orgID: string) {
  return useDashboardMutation(
    orgID,
    ({ id, widgets, baseVersion }: { id: string; widgets: Widget[]; baseVersion: number }) =>
      request<Dashboard>('POST', `${base(orgID)}/${id}/versions`, {
        doc: { widgets } satisfies DashboardDoc,
        doc_schema: docSchema,
        base_version: baseVersion,
      }),
  )
}

export function useUpdateDashboard(orgID: string) {
  return useDashboardMutation(
    orgID,
    ({ id, ...input }: { id: string; title?: string; restricted?: boolean; editors?: string[] }) =>
      request<Dashboard>('PATCH', `${base(orgID)}/${id}`, input),
  )
}

export function useSetDashboardArchived(orgID: string) {
  return useDashboardMutation(orgID, ({ id, archived }: { id: string; archived: boolean }) =>
    request<Dashboard>('POST', `${base(orgID)}/${id}/${archived ? 'archive' : 'unarchive'}`),
  )
}

type Can = (permission: string) => boolean

// These mirror core's rules.
export const canCreateDashboards = (can: Can) => can('dashboards.create') || can('dashboards.manage')

export const canManageEditing = (d: Dashboard, me: string | undefined, can: Can) =>
  can('dashboards.manage') || (can('dashboards.create') && me !== undefined && d.created_by === me)

const lastKey = (orgID: string) => `mapache.dashboard.last.${orgID}`

export const lastDashboard = (orgID: string) => localStorage.getItem(lastKey(orgID))

export function rememberDashboard(orgID: string, id: string | null) {
  if (id) localStorage.setItem(lastKey(orgID), id)
  else localStorage.removeItem(lastKey(orgID))
}

type Draft = { base: number; widgets: Widget[] }

const draftKey = (id: string) => `mapache.dashboard.draft.${id}`

export function loadDraft(id: string): Draft | null {
  try {
    const raw = localStorage.getItem(draftKey(id))
    if (!raw) return null
    const parsed = JSON.parse(raw) as Draft
    if (typeof parsed.base !== 'number' || !Array.isArray(parsed.widgets)) return null
    return { base: parsed.base, widgets: parsed.widgets.map((w) => normalizeWidget(w, gridColumns)) }
  } catch {
    return null
  }
}

export function storeDraft(id: string, draft: Draft | null) {
  if (draft) localStorage.setItem(draftKey(id), JSON.stringify(draft))
  else localStorage.removeItem(draftKey(id))
}

// sameWidgets compares layouts regardless of key order, since stored
// documents come back with their keys reordered.
export function sameWidgets(a: Widget[], b: Widget[]) {
  return a.length === b.length && stable(a) === stable(b)
}

function stable(value: unknown): string {
  if (Array.isArray(value)) return `[${value.map(stable).join(',')}]`
  if (value && typeof value === 'object') {
    return `{${Object.keys(value)
      .filter((k) => (value as Record<string, unknown>)[k] !== undefined)
      .sort()
      .map((k) => `${JSON.stringify(k)}:${stable((value as Record<string, unknown>)[k])}`)
      .join(',')}}`
  }
  return JSON.stringify(value)
}
