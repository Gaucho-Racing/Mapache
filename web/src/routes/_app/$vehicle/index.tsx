import { createFileRoute, redirect } from '@tanstack/react-router'

export const Route = createFileRoute('/_app/$vehicle/')({
  beforeLoad: ({ params }) => {
    throw redirect({ to: '/$vehicle/dashboard', params })
  },
})
