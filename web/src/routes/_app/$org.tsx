import { Outlet, createFileRoute, notFound } from '@tanstack/react-router'
import { rememberOrg } from '@/hooks/use-org'
import { accessQuery, orgsQuery, vehiclesQuery, type Organization } from '@/lib/core'
import { flagsQuery } from '@/lib/flags'

export const Route = createFileRoute('/_app/$org')({
  beforeLoad: async ({ context: { queryClient }, params }) => {
    const find = (orgs: Organization[]) => orgs.find((o) => o.slug === params.org)
    // A cached list can predate joining or renaming an org, so check the server before giving up.
    const org = find(await queryClient.ensureQueryData(orgsQuery)) ?? find(await queryClient.fetchQuery(orgsQuery))
    if (!org) throw notFound()
    rememberOrg(org.id)
    await Promise.all([
      queryClient.ensureQueryData(accessQuery(org.id)),
      queryClient.ensureQueryData(vehiclesQuery(org.id)),
      queryClient.ensureQueryData(flagsQuery(org.id)),
    ])
    return { org }
  },
  component: Outlet,
})
