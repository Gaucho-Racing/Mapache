import { createFileRoute, redirect } from '@tanstack/react-router'
import { pickOrg } from '@/hooks/use-org'
import { orgsQuery } from '@/lib/core'
import { defaultVehicle } from '@/mocks/vehicles'

// Sends people to the organization they last used. Links that don't know the
// org, like sign-in redirects, point here.
export const Route = createFileRoute('/_app/app')({
  beforeLoad: async ({ context: { queryClient } }) => {
    const org = pickOrg(await queryClient.ensureQueryData(orgsQuery))
    throw redirect({ to: '/$org/$vehicle/dashboard', params: { org: org.slug, vehicle: defaultVehicle.id } })
  },
})
