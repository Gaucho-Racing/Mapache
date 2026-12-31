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
  units: Units | null
  created_at: string | null
  updated_at: string | null
}

export type Units = 'metric' | 'imperial'

export type Organization = {
  id: string
  slug: string
  name: string
  logo_url: string | null
  units: Units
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

export type CreatedInvite = Invite & { email_sent: boolean }

export type OrgRef = { id: string; slug: string; name: string; logo_url: string | null }

export type ReceivedInvite = {
  id: string
  org: OrgRef
  roles: RoleRef[]
  invited_by: string | null
  expires_at: string
  created_at: string
}

export type InviteCode = {
  id: string
  org_id: string
  code: string
  created_by: string | null
  expires_at: string | null
  max_uses: number | null
  uses: number
  created_at: string
  roles: RoleRef[]
}

export type InviteCodeInput = { role_ids: string[]; expires_at: string | null; max_uses: number | null }

export type InviteCodePreview = { org: OrgRef; roles: RoleRef[]; member: boolean }

export type ProfileInput = { first_name: string; last_name: string }
export type OrgInput = { name?: string; slug?: string; units?: Units }
export type APIKey = {
  id: string
  expires_at: string | null
  last_used_at: string | null
  revoked_at: string | null
  revoked_by: string | null
  created_by: string | null
  created_at: string
}

export type DeviceKind = 'mobile' | 'wingest' | 'tcm' | 'custom'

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
  hardware_id: string | null
  disabled_at: string | null
  created_by: string | null
  updated_by: string | null
  created_at: string
  updated_at: string
  connections: Connection[]
}

export type ConnectedKey = { connection: Connection; api_key: string }

export type VehicleInput = { name?: string; slug?: string; description?: string }
export type RoleInput = { name?: string; description?: string; permissions?: string[] }

const org = (id: string) => `/core/orgs/${encodeURIComponent(id)}`

export const keys = {
  me: ['me'] as const,
  uploads: ['uploads'] as const,
  catalog: ['permissions'] as const,
  orgs: ['orgs'] as const,
  org: (id: string) => ['orgs', id] as const,
  access: (id: string) => ['orgs', id, 'access'] as const,
  roles: (id: string) => ['orgs', id, 'roles'] as const,
  members: (id: string) => ['orgs', id, 'members'] as const,
  invites: (id: string) => ['orgs', id, 'invites'] as const,
  inviteCodes: (id: string) => ['orgs', id, 'invite-codes'] as const,
  receivedInvites: ['invites'] as const,
  vehicles: (id: string) => ['orgs', id, 'vehicles'] as const,
  devices: (id: string) => ['orgs', id, 'devices'] as const,
  vehicleDevices: (id: string, vehicleID: string) => ['orgs', id, 'vehicles', vehicleID, 'devices'] as const,
}

export const meQuery = queryOptions({
  queryKey: keys.me,
  queryFn: () => request<User>('GET', '/core/users/@me'),
})

export const uploadsQuery = queryOptions({
  queryKey: keys.uploads,
  queryFn: () => request<{ images: boolean }>('GET', '/core/uploads'),
  staleTime: Infinity,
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

export const inviteCodesQuery = (orgID: string) =>
  queryOptions({
    queryKey: keys.inviteCodes(orgID),
    queryFn: () => request<InviteCode[]>('GET', `${org(orgID)}/invite-codes`),
  })

export const receivedInvitesQuery = queryOptions({
  queryKey: keys.receivedInvites,
  queryFn: () => request<ReceivedInvite[]>('GET', '/core/invites'),
})

export const inviteCodePreviewQuery = (code: string) =>
  queryOptions({
    queryKey: ['invite-code', code] as const,
    queryFn: () => request<InviteCodePreview>('POST', '/core/invite-codes/preview', { code }),
    retry: false,
  })

export const vehiclesQuery = (orgID: string) =>
  queryOptions({ queryKey: keys.vehicles(orgID), queryFn: () => request<Vehicle[]>('GET', `${org(orgID)}/vehicles`) })

export const devicesQuery = (orgID: string) =>
  queryOptions({ queryKey: keys.devices(orgID), queryFn: () => request<Device[]>('GET', `${org(orgID)}/devices`) })

export const vehicleDevicesQuery = (orgID: string, vehicleID: string) =>
  queryOptions({
    queryKey: keys.vehicleDevices(orgID, vehicleID),
    queryFn: () => request<Connection[]>('GET', `${org(orgID)}/vehicles/${vehicleID}/devices`),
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

export function inviteCodeLink(code: string) {
  return `${window.location.origin}/join#${code}`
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

export function useSaveUnits() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (units: Units | null) => request<User>('PUT', '/core/users/@me/units', { units }),
    onSuccess: (user) => client.setQueryData(keys.me, user),
  })
}

export function useSetAvatar() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (image: Blob | null) =>
      image ? request<User>('PUT', '/core/users/@me/avatar', image) : request<User>('DELETE', '/core/users/@me/avatar'),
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

export function useSetOrgLogo(orgID: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (image: Blob | null) =>
      image
        ? request<Organization>('PUT', `${org(orgID)}/logo`, image)
        : request<Organization>('DELETE', `${org(orgID)}/logo`),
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

function useJoinMutation<T>(mutationFn: (input: T) => Promise<Organization>) {
  const client = useQueryClient()
  return useMutation({
    mutationFn,
    onSuccess: () =>
      Promise.all([
        client.invalidateQueries({ queryKey: keys.orgs }),
        client.invalidateQueries({ queryKey: keys.receivedInvites }),
      ]),
  })
}

export function useAcceptInvite() {
  return useJoinMutation((inviteID: string) => request<Organization>('POST', `/core/invites/${inviteID}/accept`))
}

export function useDeclineInvite() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (inviteID: string) => request<void>('POST', `/core/invites/${inviteID}/decline`),
    onSuccess: () => client.invalidateQueries({ queryKey: keys.receivedInvites }),
  })
}

export function useRedeemInviteCode() {
  return useJoinMutation((code: string) => request<Organization>('POST', '/core/invite-codes/redeem', { code }))
}

export function useCreateInviteCode(orgID: string) {
  return useOrgMutation(orgID, (input: InviteCodeInput) =>
    request<InviteCode>('POST', `${org(orgID)}/invite-codes`, input),
  )
}

export function useRevokeInviteCode(orgID: string) {
  return useOrgMutation(orgID, (codeID: string) => request<void>('DELETE', `${org(orgID)}/invite-codes/${codeID}`))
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
