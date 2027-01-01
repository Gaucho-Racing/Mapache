import { queryOptions, useQuery, type QueryClient } from '@tanstack/react-query'
import { notFound } from '@tanstack/react-router'
import { useOrg } from '@/hooks/use-org'
import { request } from '@/lib/api'
import type { Organization } from '@/lib/core'

export type Flag = 'web.debug'

type FlagsView = { flags: Flag[] }

export const flagsQuery = (orgID: string) =>
  queryOptions({
    queryKey: ['orgs', orgID, 'flags'],
    queryFn: () => request<FlagsView>('GET', `/core/orgs/${orgID}/flags`),
    staleTime: 60_000,
  })

export async function requireFlag(context: { queryClient: QueryClient; org: Organization }, flag: Flag) {
  const { flags } = await context.queryClient.ensureQueryData(flagsQuery(context.org.id))
  if (!flags.includes(flag)) throw notFound()
}

export function useFlags(): Flag[] {
  const org = useOrg()
  return useQuery(flagsQuery(org.id)).data?.flags ?? []
}
