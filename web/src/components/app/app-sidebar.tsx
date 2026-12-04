import { Link } from '@tanstack/react-router'
import {
  Activity,
  Car,
  ChevronsUpDown,
  Database,
  Flag,
  Gauge,
  LogOut,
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

type NavItem = { label: string; icon: LucideIcon; to?: '/dashboard'; live?: boolean }

const groups: { label: string; items: NavItem[] }[] = [
  {
    label: 'Monitor',
    items: [
      { label: 'Dashboard', icon: Gauge, to: '/dashboard' },
      { label: 'Live', icon: Activity, live: true },
      { label: 'Sessions', icon: Flag },
    ],
  },
  {
    label: 'Analyze',
    items: [
      { label: 'Signals', icon: Search },
      { label: 'Queries', icon: Database },
    ],
  },
  {
    label: 'Manage',
    items: [
      { label: 'Vehicles', icon: Car },
      { label: 'Settings', icon: Settings },
    ],
  },
]

const vehicles = [
  { id: 'gr26', name: 'GR26', season: '2026 season' },
  { id: 'gr25', name: 'GR25', season: '2025 season' },
]

const activeItem =
  'relative bg-sidebar-accent font-medium text-sidebar-accent-foreground before:absolute before:inset-y-1.5 before:-left-2 before:w-0.5 before:rounded-full before:bg-hud [&>svg]:text-hud'

export function AppSidebar() {
  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <SidebarMenuButton size="lg" className="data-[state=open]:bg-sidebar-accent">
                  <div className="flex aspect-square size-8 items-center justify-center rounded-lg bg-linear-to-br from-gr-pink to-gr-purple">
                    <img src="/mapache.png" alt="" className="h-3.5 w-auto brightness-0 invert" />
                  </div>
                  <div className="grid flex-1 text-left leading-tight">
                    <span className="truncate font-display text-base leading-tight font-semibold tracking-wide">
                      Mapache
                    </span>
                    <span className="truncate font-mono text-[11px] text-muted-foreground">GR26 · 2026</span>
                  </div>
                  <ChevronsUpDown className="ml-auto" />
                </SidebarMenuButton>
              </DropdownMenuTrigger>
              <DropdownMenuContent className="w-56" align="start">
                <DropdownMenuLabel className="text-xs text-muted-foreground">Vehicle</DropdownMenuLabel>
                {vehicles.map((v) => (
                  <DropdownMenuItem key={v.id}>
                    <Car />
                    <span className="flex-1 font-medium">{v.name}</span>
                    <span className="text-xs text-muted-foreground">{v.season}</span>
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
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
                  {item.to ? (
                    <SidebarMenuButton asChild tooltip={item.label}>
                      <Link to={item.to} activeProps={{ className: activeItem }}>
                        <item.icon />
                        <span>{item.label}</span>
                      </Link>
                    </SidebarMenuButton>
                  ) : (
                    <SidebarMenuButton tooltip={`${item.label} · coming soon`} aria-disabled className="opacity-60">
                      <item.icon />
                      <span>{item.label}</span>
                    </SidebarMenuButton>
                  )}
                  {item.live && (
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
                    <AvatarFallback className="rounded-lg text-xs">AR</AvatarFallback>
                  </Avatar>
                  <div className="grid flex-1 text-left text-sm leading-tight">
                    <span className="truncate font-medium">Alex Rivera</span>
                    <span className="truncate text-xs text-muted-foreground">Data acquisition</span>
                  </div>
                  <ChevronsUpDown className="ml-auto" />
                </SidebarMenuButton>
              </DropdownMenuTrigger>
              <DropdownMenuContent className="w-56" side="top" align="start">
                <DropdownMenuItem>
                  <Settings />
                  Account settings
                </DropdownMenuItem>
                <DropdownMenuSeparator />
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
