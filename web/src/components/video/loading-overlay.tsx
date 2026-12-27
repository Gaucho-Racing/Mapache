import { LoaderCircle } from 'lucide-react'
import { cn } from '@/lib/utils'

export function LoadingOverlay({ show, detail }: { show: boolean; detail?: string | null }) {
  return (
    <div
      role="status"
      aria-live="polite"
      className={cn(
        'pointer-events-none absolute inset-0 flex items-center justify-center transition-opacity',
        show ? 'opacity-100 delay-300 duration-200' : 'opacity-0 duration-100',
      )}
    >
      {show && (
        <div className="flex items-center gap-2 rounded-full bg-black/70 px-3 py-1.5 text-xs text-white">
          <LoaderCircle className="size-4 animate-spin" />
          <span>Loading</span>
          {detail && <span className="font-mono text-white/70 tabular-nums">{detail}</span>}
        </div>
      )}
    </div>
  )
}
