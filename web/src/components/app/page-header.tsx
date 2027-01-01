import { Link } from '@tanstack/react-router'
import { Bug, ChevronsUpDown, Settings2 } from 'lucide-react'
import type { ReactNode } from 'react'
import { VehicleStatus } from '@/components/app/vehicle-status'
import { Badge } from '@/components/ui/badge'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Separator } from '@/components/ui/separator'
import { SidebarTrigger } from '@/components/ui/sidebar'
import { useOrg } from '@/hooks/use-org'
import { useCurrentVehicle, useVehicles } from '@/hooks/use-vehicle'

type PageHeaderProps = {
  title: string
  scope: 'vehicle' | 'org'
  parent?: ReactNode
  debug?: boolean
  children?: ReactNode
}

export function PageHeader({ title, scope, parent, debug, children }: PageHeaderProps) {
  const org = useOrg()
  return (
    <header className="sticky top-0 z-20 flex h-14 shrink-0 items-center gap-2 border-b bg-background/80 px-4 backdrop-blur">
      <SidebarTrigger className="-ml-1" />
      <Separator orientation="vertical" className="mx-1 data-[orientation=vertical]:h-4" />
      <nav className="flex min-w-0 items-center gap-1.5 text-sm">
        {scope === 'vehicle' ? <VehicleSwitcher /> : <span className="truncate text-muted-foreground">{org.name}</span>}
        <span className="text-subtle-foreground">/</span>
        {parent && (
          <>
            {parent}
            <span className="text-subtle-foreground">/</span>
          </>
        )}
        <span className="truncate font-medium">{title}</span>
        {debug && (
          <Badge variant="debug" className="ml-1">
            <Bug />
            Debug
          </Badge>
        )}
      </nav>
      <div className="ml-auto flex items-center gap-2">{children}</div>
    </header>
  )
}

function VehicleSwitcher() {
  const org = useOrg()
  const current = useCurrentVehicle()
  const vehicles = useVehicles().filter((v) => !v.archived_at || v.id === current.id)

  return (
    <DropdownMenu>
      <DropdownMenuTrigger className="-ml-1.5 flex h-7 items-center gap-1.5 rounded-md px-1.5 font-medium outline-none hover:bg-muted focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=open]:bg-muted">
        {current.name}
        <ChevronsUpDown className="size-3.5 text-muted-foreground" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-64">
        <DropdownMenuLabel className="text-xs text-muted-foreground">Vehicles</DropdownMenuLabel>
        {vehicles.map((v) => (
          <DropdownMenuItem key={v.id} selected={v.id === current.id} asChild>
            <Link to="." params={(prev) => ({ ...prev, vehicle: v.slug })}>
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="truncate font-medium">{v.name}</span>
                <VehicleStatus vehicle={v} />
              </div>
            </Link>
          </DropdownMenuItem>
        ))}
        <DropdownMenuSeparator />
        <DropdownMenuItem asChild>
          <Link to="/$org/vehicles" params={{ org: org.slug }}>
            <Settings2 />
            Manage vehicles
          </Link>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
