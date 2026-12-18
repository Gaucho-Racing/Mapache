import { createFileRoute, notFound } from '@tanstack/react-router'
import { landOn } from '@/hooks/use-vehicle'
import { orgsQuery } from '@/lib/core'

export const Route = createFileRoute('/_app/$org/')({
  beforeLoad: async ({ context: { queryClient }, params }) => {
    const org = (await queryClient.ensureQueryData(orgsQuery)).find((o) => o.slug === params.org)
    if (!org) throw notFound()
    return landOn(queryClient, org)
  },
})
