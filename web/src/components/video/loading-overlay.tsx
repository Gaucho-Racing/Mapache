import { LoaderCircle } from 'lucide-react'
import { useState } from 'react'
import { cn } from '@/lib/utils'

export function LoadingOverlay({ show, detail }: { show: boolean; detail?: string | null }) {
  const [lastDetail, setLastDetail] = useState(detail)
  if (detail && detail !== lastDetail) setLastDetail(detail)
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
        <div className="flex flex-col items-center rounded-lg bg-black/70 px-4 py-3 text-xs text-white">
          <LoaderCircle className="size-6 animate-spin" />
          <span className="mt-1.5">Loading</span>
          <div
            className={cn(
              'grid transition-[grid-template-rows,grid-template-columns,opacity] duration-200 ease-out',
              detail ? 'grid-cols-[1fr] grid-rows-[1fr] opacity-100' : 'grid-cols-[0fr] grid-rows-[0fr] opacity-0',
            )}
          >
            <div className="min-h-0 min-w-0 overflow-hidden">
              <span className="block pt-1 font-mono whitespace-nowrap text-white/70 tabular-nums">{lastDetail}</span>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
