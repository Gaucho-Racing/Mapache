import { Cpu, Monitor, RadioTower, Smartphone, type LucideIcon } from 'lucide-react'
import type { DeviceKind } from '@/lib/core'

export const deviceKinds: Record<DeviceKind, { label: string; description: string; icon: LucideIcon }> = {
  mobile: {
    label: 'Mapache Mobile',
    description: 'A phone running the official Mapache Mobile app.',
    icon: Smartphone,
  },
  wingest: {
    label: 'Mapache Wingest',
    description: 'A Windows PC sending F1 25 telemetry and recordings from Mapache Wingest.',
    icon: Monitor,
  },
  tcm: {
    label: 'Mapache TCM',
    description: 'Official Mapache telemetry hardware that rides on the car.',
    icon: Cpu,
  },
  custom: {
    label: 'Custom device',
    description: 'Any third-party device built to send telemetry to Mapache.',
    icon: RadioTower,
  },
}
