import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useParams } from '@tanstack/react-router'
import { accessQuery, orgsQuery, type Organization } from '@/lib/core'

const STORAGE_KEY = 'mapache.org'

export function rememberOrg(id: string) {
  try {
    localStorage.setItem(STORAGE_KEY, id)
  } catch {
    // Without storage, /app falls back to the first organization.
  }
}

function lastOrg() {
  try {
    return localStorage.getItem(STORAGE_KEY)
  } catch {
    return null
  }
}

export function pickOrg(orgs: Organization[]) {
  const last = lastOrg()
  return orgs.find((o) => o.id === last) ?? orgs[0]
}

export function useOrgs() {
  return useSuspenseQuery(orgsQuery).data
}

// The org comes from the URL. Pages outside an org, like /account, fall back
// to the last one used. The _app layout guarantees there is at least one.
export function useOrg() {
  const orgs = useOrgs()
  const { org: slug } = useParams({ strict: false })
  return orgs.find((o) => o.slug === slug) ?? pickOrg(orgs)
}

export function useAccess(orgID: string) {
  const { data } = useQuery(accessQuery(orgID))
  const owner = data?.owner ?? false
  const permissions = data?.permissions ?? []
  return {
    owner,
    can: (permission: string) => owner || permissions.includes(permission),
    // Mirrors core's rule: nobody hands out a role carrying more than they hold.
    canGrant: (role: { system: boolean; permissions: string[] }) =>
      owner || (!role.system && role.permissions.every((p) => permissions.includes(p))),
  }
}
