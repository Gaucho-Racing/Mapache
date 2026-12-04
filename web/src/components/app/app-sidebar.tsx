import { Link } from '@tanstack/react-router'
import {
  Activity,
  Car,
  Check,
  ChevronsUpDown,
  Database,
  Flag,
  Gauge,
  LogOut,
  Plus,
  Search,
  Settings,
  type LucideIcon,
} from 'lucide-react'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
} from '@/components/ui/sidebar'
import { useVehicle } from '@/hooks/use-vehicle'
import { currentUser, organizations } from '@/mocks/org'

type VehicleRoute =
  '/$vehicle/dashboard' | '/$vehicle/live' | '/$vehicle/sessions' | '/$vehicle/signals' | '/$vehicle/queries'
type OrgRoute = '/vehicles' | '/settings'
type NavItem = { label: string; icon: LucideIcon; live?: boolean } & (
  { scope: 'vehicle'; to: VehicleRoute } | { scope: 'org'; to: OrgRoute }
)

const groups: { label: string; items: NavItem[] }[] = [
  {
    label: 'Monitor',
    items: [
      { label: 'Dashboard', icon: Gauge, scope: 'vehicle', to: '/$vehicle/dashboard' },
      { label: 'Live', icon: Activity, scope: 'vehicle', to: '/$vehicle/live', live: true },
      { label: 'Sessions', icon: Flag, scope: 'vehicle', to: '/$vehicle/sessions' },
    ],
  },
  {
    label: 'Analyze',
    items: [
      { label: 'Signals', icon: Search, scope: 'vehicle', to: '/$vehicle/signals' },
      { label: 'Queries', icon: Database, scope: 'vehicle', to: '/$vehicle/queries' },
    ],
  },
  {
    label: 'Manage',
    items: [
      { label: 'Vehicles', icon: Car, scope: 'org', to: '/vehicles' },
      { label: 'Settings', icon: Settings, scope: 'org', to: '/settings' },
    ],
  },
]

const activeItem =
  'relative bg-sidebar-accent font-medium text-sidebar-accent-foreground before:absolute before:inset-y-1.5 before:-left-2 before:w-0.5 before:rounded-full before:bg-hud [&>svg]:text-hud'

export function AppSidebar() {
  const vehicle = useVehicle()

  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              asChild
              size="lg"
              tooltip="Mapache"
              className="hover:bg-transparent active:bg-transparent"
            >
              <Link to="/">
                <div className="flex aspect-square size-8 shrink-0 items-center justify-center">
                  <img src="/mapache.png" alt="" className="h-6 w-auto" />
                </div>
                <span className="truncate font-display text-2xl leading-none font-bold">Mapache</span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>

      <SidebarContent>
        {groups.map((group) => (
          <SidebarGroup key={group.label}>
            <SidebarGroupLabel>{group.label}</SidebarGroupLabel>
            <SidebarMenu>
              {group.items.map((item) => (
                <SidebarMenuItem key={item.label}>
                  <SidebarMenuButton asChild tooltip={item.label}>
                    {item.scope === 'vehicle' ? (
                      <Link to={item.to} params={{ vehicle: vehicle.id }} activeProps={{ className: activeItem }}>
                        <item.icon />
                        <span>{item.label}</span>
                      </Link>
                    ) : (
                      <Link to={item.to} activeProps={{ className: activeItem }}>
                        <item.icon />
                        <span>{item.label}</span>
                      </Link>
                    )}
                  </SidebarMenuButton>
                  {item.live && vehicle.status === 'live' && (
                    <SidebarMenuBadge className="gap-1.5 font-mono text-[10px] tracking-wider text-status-good uppercase">
                      <span className="size-1.5 rounded-full bg-status-good" />
                      Live
                    </SidebarMenuBadge>
                  )}
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </SidebarGroup>
        ))}
      </SidebarContent>

      <SidebarFooter>
        <SidebarMenu>
          <SidebarMenuItem>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <SidebarMenuButton size="lg" className="data-[state=open]:bg-sidebar-accent">
                  <Avatar className="size-8 rounded-lg">
                    <AvatarFallback className="rounded-lg text-xs">{currentUser.initials}</AvatarFallback>
                  </Avatar>
                  <div className="grid flex-1 text-left text-sm leading-tight">
                    <span className="truncate font-medium">{currentUser.name}</span>
                    <span className="truncate text-xs text-muted-foreground">{organizations[0].name}</span>
                  </div>
                  <ChevronsUpDown className="ml-auto" />
                </SidebarMenuButton>
              </DropdownMenuTrigger>
              <DropdownMenuContent className="w-64" side="top" align="start">
                <DropdownMenuLabel className="flex flex-col gap-0.5 font-normal">
                  <span className="text-sm font-medium">{currentUser.name}</span>
                  <span className="text-xs text-muted-foreground">{currentUser.title}</span>
                </DropdownMenuLabel>
                <DropdownMenuSeparator />
                <DropdownMenuLabel className="text-xs text-muted-foreground">Organizations</DropdownMenuLabel>
                {organizations.map((org, i) => (
                  <DropdownMenuItem key={org.id}>
                    <span className="flex size-6 items-center justify-center rounded-md border bg-panel-raised text-[10px] font-semibold">
                      {org.initials}
                    </span>
                    <span className="flex-1">{org.name}</span>
                    {i === 0 && <Check className="stroke-3" />}
                  </DropdownMenuItem>
                ))}
                <DropdownMenuItem className="text-muted-foreground">
                  <span className="flex size-6 items-center justify-center rounded-md border border-dashed">
                    <Plus />
                  </span>
                  Create organization
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem>
                  <Settings />
                  Account settings
                </DropdownMenuItem>
                <DropdownMenuItem>
                  <LogOut />
                  Sign out
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}
