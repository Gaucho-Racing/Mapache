import { useEffect, useState } from 'react'
import { subscribeLive, type LiveFrame, type LiveSpec, type LiveStatus } from '@/lib/live-client'
import type { QueryProblem } from '@/lib/query'

export type { LiveFrame, LiveLag, LiveSpec, LiveStatus } from '@/lib/live-client'

export function useLiveQuery(orgId: string, vehicleId: string, spec: LiveSpec | null) {
  const [frame, setFrame] = useState<LiveFrame | null>(null)
  const [status, setStatus] = useState<LiveStatus>('connecting')
  const [problem, setProblem] = useState<QueryProblem | null>(null)
  const key = spec ? JSON.stringify(spec) : null

  useEffect(() => {
    if (!key) return
    setFrame(null)
    setProblem(null)
    return subscribeLive(orgId, vehicleId, JSON.parse(key) as LiveSpec, {
      onFrame: setFrame,
      onStatus: setStatus,
      onProblem: setProblem,
    })
  }, [orgId, vehicleId, key])

  return { frame, status, problem }
}
