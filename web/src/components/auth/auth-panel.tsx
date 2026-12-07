import { useEffect, useState, type ReactNode } from 'react'
import { EntryCard } from '@/components/auth/entry-card'
import { TelemetryPanel } from '@/components/auth/telemetry-panel'

const EXIT_MS = 450

export function AuthPanel({ mode }: { mode: 'telemetry' | 'entry' }) {
  return (
    <div className="relative h-full overflow-hidden bg-panel">
      <div className="absolute inset-0 [background-image:linear-gradient(var(--border)_1px,transparent_1px),linear-gradient(90deg,var(--border)_1px,transparent_1px)] [mask-image:radial-gradient(ellipse_at_center,black,transparent_75%)] [background-size:40px_40px]" />
      <div className="absolute -top-32 -left-32 size-[28rem] rounded-full bg-gr-purple/25 blur-[120px]" />
      <div className="absolute -right-24 -bottom-40 size-[26rem] rounded-full bg-gr-pink/20 blur-[120px]" />
      <Layer show={mode === 'telemetry'}>
        <TelemetryPanel />
      </Layer>
      <Layer show={mode === 'entry'}>
        <EntryCard />
      </Layer>
    </div>
  )
}

// Keeps a layer mounted while it animates out, so the two views cross over.
function Layer({ show, children }: { show: boolean; children: ReactNode }) {
  const [mounted, setMounted] = useState(show)
  if (show && !mounted) setMounted(true)

  useEffect(() => {
    if (show) return
    const id = setTimeout(() => setMounted(false), EXIT_MS)
    return () => clearTimeout(id)
  }, [show])

  if (!mounted) return null
  return (
    <div
      data-state={show ? 'open' : 'closed'}
      className="absolute inset-0 fill-mode-both data-[state=closed]:pointer-events-none data-[state=closed]:animate-out data-[state=closed]:duration-450 data-[state=closed]:ease-in data-[state=closed]:zoom-out-90 data-[state=closed]:fade-out data-[state=open]:animate-in data-[state=open]:delay-200 data-[state=open]:duration-600 data-[state=open]:ease-out data-[state=open]:fade-in data-[state=open]:zoom-in-110"
    >
      {children}
    </div>
  )
}
