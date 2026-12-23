import { queryOptions, useMutation, useQueryClient } from '@tanstack/react-query'
import { request } from '@/lib/api'

export type Entity = {
  id: string
  type: 'user' | 'service_account'
  email: string
  disabled_at: string | null
  created_at: string
}

export type User = {
  entity_id: string
  entity: Entity
  first_name: string | null
  last_name: string | null
  avatar_url: string | null
  created_at: string | null
  updated_at: string | null
}

export type Organization = {
  id: string
  slug: string
  name: string
  logo_url: string | null
  created_by: string | null
  created_at: string
  updated_at: string
}

export type Vehicle = {
  id: string
  org_id: string
  slug: string
  name: string
  description: string
  archived_at: string | null
  archived_by: string | null
  created_by: string | null
  updated_by: string | null
  created_at: string
  updated_at: string
}

export type PermissionDefinition = { key: string; label: string; description: string }

export type Access = { owner: boolean; permissions: string[] }

export type Role = {
  id: string
  org_id: string
  name: string
  description: string
  system: boolean
  permissions: string[]
  members: number
  created_at: string
  updated_at: string
}

export type RoleRef = { id: string; name: string; system: boolean }

export type Member = {
  entity_id: string
  entity_type: Entity['type']
  email: string
  first_name: string | null
  last_name: string | null
  avatar_url: string | null
  roles: RoleRef[]
  joined_at: string
}

export type Invite = {
  id: string
  org_id: string
  email: string
  invited_by: string | null
  expires_at: string
  created_at: string
  roles: RoleRef[]
}

export type CreatedInvite = Invite & { token: string }

export type ProfileInput = { first_name: string; last_name: string; avatar_url?: string | null }
export type OrgInput = { name?: string; slug?: string; logo_url?: string | null }
export type APIKey = {
  id: string
  expires_at: string | null
  last_used_at: string | null
  revoked_at: string | null
  revoked_by: string | null
  created_by: string | null
  created_at: string
}

export type DeviceKind = 'mobile' | 'tcm' | 'custom'

export type Connection = {
  device_id: string
  device_name: string
  device_kind: DeviceKind
  device_disabled_at: string | null
  vehicle_id: string
  key: APIKey
  kafka_enabled_at: string | null
  created_by: string | null
  created_at: string
}

export type Device = {
  id: string
  org_id: string
  kind: DeviceKind
  name: string
  disabled_at: string | null
  created_by: string | null
  updated_by: string | null
  created_at: string
  updated_at: string
  connections: Connection[]
}

export type ConnectedKey = { connection: Connection; api_key: string }

export type DashboardScope = 'personal' | 'template'

// Raw as stored; parseDocument in src/dashboard/doc.ts checks and types it.
export type DashboardDoc = Record<string, unknown>

export type Dashboard = {
  id: string
  org_id: string
  scope: DashboardScope
  owner_id: string | null
  title: string
  forked_from: string | null
  forked_from_version: number | null
  archived_at: string | null
  archived_by: string | null
  created_by: string | null
  updated_by: string | null
  created_at: string
  updated_at: string
  version: number
}

export type DashboardWithDoc = Dashboard & { doc_schema: number; message?: string; doc: DashboardDoc }

export type DashboardVersion = {
  version: number
  doc_schema: number
  message: string
  created_by: string | null
  created_at: string
}

export type DashboardVersionInput = {
  doc: DashboardDoc
  doc_schema: number
  message?: string
  forked_from_version?: number
}

// state is raw as stored; parseViewState in src/dashboard/view.ts checks it.
export type SavedView = {
  id: string
  org_id: string
  dashboard_id: string | null
  owner_id: string
  name: string
  state: Record<string, unknown>
  created_at: string
}

export type ShareLink = {
  id: string
  org_id: string
  dashboard_id: string
  dashboard_version: number
  state: Record<string, unknown>
  created_by: string | null
  created_at: string
}

export type OpenedShareLink = ShareLink & { title: string; doc_schema: number; doc: DashboardDoc }

export type VehicleInput = { name?: string; slug?: string; description?: string }
export type RoleInput = { name?: string; description?: string; permissions?: string[] }

const org = (id: string) => `/core/orgs/${encodeURIComponent(id)}`

export const keys = {
  me: ['me'] as const,
  catalog: ['permissions'] as const,
  orgs: ['orgs'] as const,
  org: (id: string) => ['orgs', id] as const,
  access: (id: string) => ['orgs', id, 'access'] as const,
  roles: (id: string) => ['orgs', id, 'roles'] as const,
  members: (id: string) => ['orgs', id, 'members'] as const,
  invites: (id: string) => ['orgs', id, 'invites'] as const,
  vehicles: (id: string) => ['orgs', id, 'vehicles'] as const,
  devices: (id: string) => ['orgs', id, 'devices'] as const,
  vehicleDevices: (id: string, vehicleID: string) => ['orgs', id, 'vehicles', vehicleID, 'devices'] as const,
  dashboards: (id: string) => ['orgs', id, 'dashboards'] as const,
  dashboard: (id: string, dashboardID: string) => ['orgs', id, 'dashboards', dashboardID] as const,
  dashboardVersions: (id: string, dashboardID: string) => ['orgs', id, 'dashboards', dashboardID, 'versions'] as const,
  dashboardVersion: (id: string, dashboardID: string, version: number) =>
    ['orgs', id, 'dashboards', dashboardID, 'versions', version] as const,
  savedViews: (id: string) => ['orgs', id, 'saved-views'] as const,
  shareLink: (id: string, linkID: string) => ['orgs', id, 'share-links', linkID] as const,
}

export const meQuery = queryOptions({
  queryKey: keys.me,
  queryFn: () => request<User>('GET', '/core/users/@me'),
})

export const catalogQuery = queryOptions({
  queryKey: keys.catalog,
  queryFn: () => request<PermissionDefinition[]>('GET', '/core/permissions'),
  staleTime: Infinity,
})

export const orgsQuery = queryOptions({
  queryKey: keys.orgs,
  queryFn: () => request<Organization[]>('GET', '/core/orgs'),
})

export const accessQuery = (orgID: string) =>
  queryOptions({ queryKey: keys.access(orgID), queryFn: () => request<Access>('GET', `${org(orgID)}/permissions`) })

export const rolesQuery = (orgID: string) =>
  queryOptions({ queryKey: keys.roles(orgID), queryFn: () => request<Role[]>('GET', `${org(orgID)}/roles`) })

export const membersQuery = (orgID: string) =>
  queryOptions({ queryKey: keys.members(orgID), queryFn: () => request<Member[]>('GET', `${org(orgID)}/members`) })

export const invitesQuery = (orgID: string) =>
  queryOptions({ queryKey: keys.invites(orgID), queryFn: () => request<Invite[]>('GET', `${org(orgID)}/invites`) })

export const vehiclesQuery = (orgID: string) =>
  queryOptions({ queryKey: keys.vehicles(orgID), queryFn: () => request<Vehicle[]>('GET', `${org(orgID)}/vehicles`) })

export const devicesQuery = (orgID: string) =>
  queryOptions({ queryKey: keys.devices(orgID), queryFn: () => request<Device[]>('GET', `${org(orgID)}/devices`) })

export const vehicleDevicesQuery = (orgID: string, vehicleID: string) =>
  queryOptions({
    queryKey: keys.vehicleDevices(orgID, vehicleID),
    queryFn: () => request<Connection[]>('GET', `${org(orgID)}/vehicles/${vehicleID}/devices`),
  })

const dashboard = (orgID: string, dashboardID: string) => `${org(orgID)}/dashboards/${encodeURIComponent(dashboardID)}`

export const dashboardsQuery = (orgID: string) =>
  queryOptions({
    queryKey: keys.dashboards(orgID),
    queryFn: () => request<Dashboard[]>('GET', `${org(orgID)}/dashboards`),
  })

export const dashboardQuery = (orgID: string, dashboardID: string) =>
  queryOptions({
    queryKey: keys.dashboard(orgID, dashboardID),
    queryFn: () => request<DashboardWithDoc>('GET', dashboard(orgID, dashboardID)),
  })

export const dashboardVersionsQuery = (orgID: string, dashboardID: string) =>
  queryOptions({
    queryKey: keys.dashboardVersions(orgID, dashboardID),
    queryFn: () => request<DashboardVersion[]>('GET', `${dashboard(orgID, dashboardID)}/versions`),
  })

// Saved versions never change, so one fetched version stays fresh forever.
export const dashboardVersionQuery = (orgID: string, dashboardID: string, version: number) =>
  queryOptions({
    queryKey: keys.dashboardVersion(orgID, dashboardID, version),
    queryFn: () => request<DashboardWithDoc>('GET', `${dashboard(orgID, dashboardID)}/versions/${version}`),
    staleTime: Infinity,
  })

export const savedViewsQuery = (orgID: string) =>
  queryOptions({
    queryKey: keys.savedViews(orgID),
    queryFn: () => request<SavedView[]>('GET', `${org(orgID)}/saved-views`),
  })

// A link pins a version and never changes.
export const shareLinkQuery = (orgID: string, linkID: string) =>
  queryOptions({
    queryKey: keys.shareLink(orgID, linkID),
    queryFn: () => request<OpenedShareLink>('GET', `${org(orgID)}/share-links/${encodeURIComponent(linkID)}`),
    staleTime: Infinity,
  })

export function displayName(person: { first_name: string | null; last_name: string | null; email?: string }) {
  const name = [person.first_name, person.last_name].filter(Boolean).join(' ')
  return name || person.email || 'Unnamed'
}

export function initials(text: string) {
  const words = text.split(/[\s@._-]+/).filter(Boolean)
  return (
    words
      .slice(0, 2)
      .map((w) => w[0])
      .join('')
      .toUpperCase() || '?'
  )
}

export function roleSummary(roles: RoleRef[]) {
  return roles.length ? roles.map((r) => r.name).join(', ') : 'No roles'
}

export function inviteLink(token: string) {
  return `${window.location.origin}/invite#${token}`
}

export function useSaveProfile() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (input: ProfileInput) => request<User>('PUT', '/core/users/@me', input),
    onSuccess: (user) => {
      client.setQueryData(keys.me, user)
      void client.invalidateQueries({ queryKey: keys.orgs, predicate: (q) => q.queryKey[2] === 'members' })
    },
  })
}

export function useCreateOrg() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (input: Required<Pick<OrgInput, 'name' | 'slug'>>) =>
      request<Organization>('POST', '/core/orgs', input),
    onSuccess: () => client.invalidateQueries({ queryKey: keys.orgs }),
  })
}

export function useUpdateOrg(orgID: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (input: OrgInput) => request<Organization>('PATCH', org(orgID), input),
    onSuccess: () => client.invalidateQueries({ queryKey: keys.orgs }),
  })
}

export function useDeleteOrg(orgID: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: () => request<void>('DELETE', org(orgID)),
    onSuccess: () => {
      client.removeQueries({ queryKey: keys.org(orgID) })
      return client.invalidateQueries({ queryKey: keys.orgs, exact: true })
    },
  })
}

function useOrgMutation<TInput, TResult>(orgID: string, fn: (input: TInput) => Promise<TResult>) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSettled: () => client.invalidateQueries({ queryKey: keys.org(orgID) }),
  })
}

export function useCreateRole(orgID: string) {
  return useOrgMutation(orgID, (input: RoleInput) => request<Role>('POST', `${org(orgID)}/roles`, input))
}

export function useUpdateRole(orgID: string) {
  return useOrgMutation(orgID, ({ id, ...input }: RoleInput & { id: string }) =>
    request<Role>('PATCH', `${org(orgID)}/roles/${id}`, input),
  )
}

export function useDeleteRole(orgID: string) {
  return useOrgMutation(orgID, (roleID: string) => request<void>('DELETE', `${org(orgID)}/roles/${roleID}`))
}

export function useSetMemberRoles(orgID: string) {
  return useOrgMutation(orgID, ({ entityID, roleIDs }: { entityID: string; roleIDs: string[] }) =>
    request<Member>('PUT', `${org(orgID)}/members/${entityID}/roles`, { role_ids: roleIDs }),
  )
}

export function useRemoveMember(orgID: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (entityID: string) => request<void>('DELETE', `${org(orgID)}/members/${entityID}`),
    onSettled: () => client.invalidateQueries({ queryKey: keys.orgs }),
  })
}

export function useCreateInvite(orgID: string) {
  return useOrgMutation(orgID, (input: { email: string; role_ids: string[] }) =>
    request<CreatedInvite>('POST', `${org(orgID)}/invites`, input),
  )
}

export function useRevokeInvite(orgID: string) {
  return useOrgMutation(orgID, (inviteID: string) => request<void>('DELETE', `${org(orgID)}/invites/${inviteID}`))
}

export function useAcceptInvite() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (token: string) => request<Organization>('POST', '/core/invites/accept', { token }),
    onSuccess: () => client.invalidateQueries({ queryKey: keys.orgs }),
  })
}

export function useCreateVehicle(orgID: string) {
  return useOrgMutation(orgID, (input: Required<Pick<VehicleInput, 'name' | 'slug'>> & VehicleInput) =>
    request<Vehicle>('POST', `${org(orgID)}/vehicles`, input),
  )
}

export function useUpdateVehicle(orgID: string) {
  return useOrgMutation(orgID, ({ id, ...input }: VehicleInput & { id: string }) =>
    request<Vehicle>('PATCH', `${org(orgID)}/vehicles/${id}`, input),
  )
}

export function useSetVehicleArchived(orgID: string) {
  return useOrgMutation(orgID, ({ id, archived }: { id: string; archived: boolean }) =>
    request<Vehicle>('POST', `${org(orgID)}/vehicles/${id}/${archived ? 'archive' : 'unarchive'}`),
  )
}

export function useCreateDevice(orgID: string) {
  return useOrgMutation(orgID, (input: { kind: DeviceKind; name: string }) =>
    request<Device>('POST', `${org(orgID)}/devices`, input),
  )
}

export function useRenameDevice(orgID: string) {
  return useOrgMutation(orgID, ({ id, name }: { id: string; name: string }) =>
    request<Device>('PATCH', `${org(orgID)}/devices/${id}`, { name }),
  )
}

export function useSetDeviceDisabled(orgID: string) {
  return useOrgMutation(orgID, ({ id, disabled }: { id: string; disabled: boolean }) =>
    request<Device>('POST', `${org(orgID)}/devices/${id}/${disabled ? 'disable' : 'enable'}`),
  )
}

const connection = (orgID: string, vehicleID: string, deviceID: string) =>
  `${org(orgID)}/vehicles/${vehicleID}/devices/${deviceID}`

type ConnectionRef = { vehicleID: string; deviceID: string }

export function useConnectDevice(orgID: string) {
  return useOrgMutation(orgID, ({ vehicleID, deviceID }: ConnectionRef) =>
    request<ConnectedKey>('PUT', connection(orgID, vehicleID, deviceID)),
  )
}

export function useRotateDeviceKey(orgID: string) {
  return useOrgMutation(orgID, ({ vehicleID, deviceID }: ConnectionRef) =>
    request<ConnectedKey>('POST', `${connection(orgID, vehicleID, deviceID)}/key`),
  )
}

export function useDisconnectDevice(orgID: string) {
  return useOrgMutation(orgID, ({ vehicleID, deviceID }: ConnectionRef) =>
    request<void>('DELETE', connection(orgID, vehicleID, deviceID)),
  )
}

export function useDisconnectAllDevices(orgID: string) {
  return useOrgMutation(orgID, (vehicleID: string) =>
    request<{ disconnected: number }>('DELETE', `${org(orgID)}/vehicles/${vehicleID}/devices`),
  )
}

export function useSetKafkaEnabled(orgID: string) {
  return useOrgMutation(orgID, ({ vehicleID, deviceID, enabled }: ConnectionRef & { enabled: boolean }) =>
    request<Connection>(enabled ? 'PUT' : 'DELETE', `${connection(orgID, vehicleID, deviceID)}/kafka`),
  )
}

// Stores the returned dashboard before anything re-renders, so a save never
// flashes the layout it replaced.
function useDashboardMutation<TInput>(orgID: string, fn: (input: TInput) => Promise<DashboardWithDoc>) {
  const client = useQueryClient()
  return useOrgMutation(orgID, async (input: TInput) => {
    const saved = await fn(input)
    client.setQueryData(keys.dashboard(orgID, saved.id), saved)
    return saved
  })
}

export function useCreateDashboard(orgID: string) {
  return useDashboardMutation(orgID, (input: DashboardVersionInput & { title: string }) =>
    request<DashboardWithDoc>('POST', `${org(orgID)}/dashboards`, input),
  )
}

// Saving over a template returns a new personal copy: compare the returned id
// with the one saved to know whether to navigate to it.
export function useSaveDashboard(orgID: string) {
  return useDashboardMutation(
    orgID,
    ({ id, baseVersion, ...input }: DashboardVersionInput & { id: string; baseVersion: number }) =>
      request<DashboardWithDoc>('POST', `${dashboard(orgID, id)}/versions`, { ...input, base_version: baseVersion }),
  )
}

export function usePublishDashboard(orgID: string) {
  return useDashboardMutation(orgID, ({ id, template }: { id: string; template?: { id: string; replaces: number } }) =>
    request<DashboardWithDoc>(
      'POST',
      `${dashboard(orgID, id)}/publish`,
      template ? { template_id: template.id, base_version: template.replaces } : undefined,
    ),
  )
}

export function useRenameDashboard(orgID: string) {
  return useDashboardMutation(orgID, ({ id, title }: { id: string; title: string }) =>
    request<DashboardWithDoc>('PATCH', dashboard(orgID, id), { title }),
  )
}

export function useSetDashboardArchived(orgID: string) {
  return useDashboardMutation(orgID, ({ id, archived }: { id: string; archived: boolean }) =>
    request<DashboardWithDoc>('POST', `${dashboard(orgID, id)}/${archived ? 'archive' : 'unarchive'}`),
  )
}

export function useCreateSavedView(orgID: string) {
  return useOrgMutation(orgID, (input: { name: string; dashboard_id?: string; state: object }) =>
    request<SavedView>('POST', `${org(orgID)}/saved-views`, input),
  )
}

export function useDeleteSavedView(orgID: string) {
  return useOrgMutation(orgID, (viewID: string) => request<void>('DELETE', `${org(orgID)}/saved-views/${viewID}`))
}

export function useCreateShareLink(orgID: string) {
  return useMutation({
    mutationFn: ({ id, ...input }: { id: string; version: number; state: object }) =>
      request<ShareLink>('POST', `${dashboard(orgID, id)}/share-links`, input),
  })
}
