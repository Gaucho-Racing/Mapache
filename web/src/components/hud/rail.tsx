import { Link } from '@tanstack/react-router'
import { Activity, Car, Database, Flag, Gauge, Search, Settings, type LucideIcon } from 'lucide-react'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

type Item = { label: string; icon: LucideIcon; to?: '/dashboard' }

const items: Item[] = [
  { label: 'Dashboard', icon: Gauge, to: '/dashboard' },
  { label: 'Live', icon: Activity },
  { label: 'Sessions', icon: Flag },
  { label: 'Signals', icon: Search },
  { label: 'Queries', icon: Database },
  { label: 'Vehicles', icon: Car },
]

const itemClass =
  'relative flex size-11 items-center justify-center text-muted-foreground transition-colors hover:bg-muted hover:text-foreground'

function RailItem({ item }: { item: Item }) {
  const content = <item.icon className="size-[18px]" strokeWidth={1.75} />
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        {item.to ? (
          <Link
            to={item.to}
            className={itemClass}
            activeProps={{
              className:
                'text-foreground bg-muted before:absolute before:inset-y-2 before:left-0 before:w-0.5 before:bg-hud',
            }}
          >
            {content}
            <span className="sr-only">{item.label}</span>
          </Link>
        ) : (
          <button type="button" aria-disabled className={cn(itemClass, 'opacity-50')}>
            {content}
            <span className="sr-only">{item.label}</span>
          </button>
        )}
      </TooltipTrigger>
      <TooltipContent side="right">{item.to ? item.label : `${item.label} · coming soon`}</TooltipContent>
    </Tooltip>
  )
}

export function Rail() {
  return (
    <nav className="sticky top-0 hidden h-svh w-14 shrink-0 flex-col items-center border-r bg-panel py-2 md:flex">
      <Link to="/" className="mb-3 flex size-10 items-center justify-center bg-linear-to-br from-gr-pink to-gr-purple">
        <img src="/mapache.png" alt="Mapache" className="h-4 w-auto brightness-0 invert" />
      </Link>
      <div className="flex flex-col gap-1">
        {items.map((item) => (
          <RailItem key={item.label} item={item} />
        ))}
      </div>
      <div className="mt-auto">
        <RailItem item={{ label: 'Settings', icon: Settings }} />
      </div>
    </nav>
  )
}
