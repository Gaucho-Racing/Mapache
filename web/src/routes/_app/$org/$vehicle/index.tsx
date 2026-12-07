import { createFileRoute, redirect } from '@tanstack/react-router'

export const Route = createFileRoute('/_app/$org/$vehicle/')({
  beforeLoad: ({ params }) => {
    throw redirect({ to: '/$org/$vehicle/dashboard', params })
  },
})
