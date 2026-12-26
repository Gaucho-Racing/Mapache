import { useQuery } from '@tanstack/react-query'
import { useOrg } from '@/hooks/use-org'
import { meQuery, type Units } from '@/lib/core'

export type Measure = { value: number; unit: string }

const systems = {
  metric: {
    speed: (ms: number): Measure => ({ value: ms * 3.6, unit: 'km/h' }),
    distance: (m: number): Measure => ({ value: m / 1000, unit: 'km' }),
    altitude: (m: number): Measure => ({ value: m, unit: 'm' }),
  },
  imperial: {
    speed: (ms: number): Measure => ({ value: ms * 2.236_936, unit: 'mph' }),
    distance: (m: number): Measure => ({ value: m / 1609.344, unit: 'mi' }),
    altitude: (m: number): Measure => ({ value: m * 3.280_84, unit: 'ft' }),
  },
} satisfies Record<Units, Record<string, (v: number) => Measure>>

export const unitLabels: Record<Units, string> = { metric: 'Metric', imperial: 'Imperial' }

// useUnits is the viewer's own choice when they made one, otherwise the
// organization's.
export function useUnits() {
  const org = useOrg()
  const me = useQuery(meQuery)
  const system: Units = me.data?.units ?? org.units ?? 'metric'
  return { system, ...systems[system] }
}
