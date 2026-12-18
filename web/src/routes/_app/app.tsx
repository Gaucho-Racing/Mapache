import { createFileRoute } from '@tanstack/react-router'
import { pickOrg } from '@/hooks/use-org'
import { landOn } from '@/hooks/use-vehicle'
import { orgsQuery } from '@/lib/core'

// Sends people to the organization they last used. Links that don't know the
// org, like sign-in redirects, point here.
export const Route = createFileRoute('/_app/app')({
  beforeLoad: async ({ context: { queryClient } }) =>
    landOn(queryClient, pickOrg(await queryClient.ensureQueryData(orgsQuery))),
})
