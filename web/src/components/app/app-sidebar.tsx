import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { Link, useNavigate, useParams } from '@tanstack/react-router'
import { useState } from 'react'
import {
  Activity,
  Bug,
  Car,
  ChevronsUpDown,
  Cpu,
  Database,
  Flag,
  Gauge,
  LogOut,
  Mail,
  Network,
  Plus,
  Search,
  Settings,
  UserRound,
  Video,
  type LucideIcon,
} from 'lucide-react'
import { CreateOrgDialog } from '@/components/app/create-org-dialog'
import { OrgMark, PersonAvatar } from '@/components/app/person-avatar'
import { Badge } from '@/components/ui/badge'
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
import { useOrg, useOrgs } from '@/hooks/use-org'
import { logout } from '@/lib/auth'
import { buildInfo } from '@/lib/build-info'
import { displayName, meQuery, receivedInvitesQuery } from '@/lib/core'
import { useFlags, type Flag as FeatureFlag } from '@/lib/flags'

type VehicleRoute =
  | '/$org/$vehicle/dashboards'
  | '/$org/$vehicle/live'
  | '/$org/$vehicle/sessions'
  | '/$org/$vehicle/videos'
  | '/$org/$vehicle/signals'
  | '/$org/$vehicle/queries'
type OrgRoute = '/$org/vehicles' | '/$org/devices' | '/$org/can-databases' | '/$org/settings'
type NavItem = { label: string; icon: LucideIcon; flag?: FeatureFlag } & (
  { scope: 'vehicle'; to: VehicleRoute } | { scope: 'org'; to: OrgRoute }
)

const groups: { label: string; items: NavItem[] }[] = [
  {
    label: 'Monitor',
    items: [
      { label: 'Dashboards', icon: Gauge, scope: 'vehicle', to: '/$org/$vehicle/dashboards' },
      { label: 'Live', icon: Activity, scope: 'vehicle', to: '/$org/$vehicle/live', flag: 'web.debug' },
      { label: 'Sessions', icon: Flag, scope: 'vehicle', to: '/$org/$vehicle/sessions' },
      { label: 'Videos', icon: Video, scope: 'vehicle', to: '/$org/$vehicle/videos', flag: 'web.debug' },
    ],
  },
  {
    label: 'Analyze',
    items: [
      { label: 'Signals', icon: Search, scope: 'vehicle', to: '/$org/$vehicle/signals' },
      { label: 'Queries', icon: Database, scope: 'vehicle', to: '/$org/$vehicle/queries' },
    ],
  },
  {
    label: 'Manage',
    items: [
      { label: 'Vehicles', icon: Car, scope: 'org', to: '/$org/vehicles' },
      { label: 'Devices', icon: Cpu, scope: 'org', to: '/$org/devices' },
      { label: 'CAN Databases', icon: Network, scope: 'org', to: '/$org/can-databases' },
      { label: 'Settings', icon: Settings, scope: 'org', to: '/$org/settings' },
    ],
  },
]

const activeItem =
  'relative bg-sidebar-accent font-medium text-sidebar-accent-foreground before:absolute before:inset-y-1.5 before:-left-2 before:w-0.5 before:rounded-full before:bg-hud [&>svg]:text-hud'

export function AppSidebar() {
  const org = useOrg()
  const vehicle = useVehicle()
  const flags = useFlags()
  const visible = groups.map((g) => ({ ...g, items: g.items.filter((i) => !i.flag || flags.includes(i.flag)) }))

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
        {visible.map((group) => (
          <SidebarGroup key={group.label}>
            <SidebarGroupLabel>{group.label}</SidebarGroupLabel>
            <SidebarMenu>
              {group.items.map((item) => (
                <SidebarMenuItem key={item.label}>
                  {item.scope === 'org' ? (
                    <SidebarMenuButton asChild tooltip={item.label}>
                      <Link to={item.to} params={{ org: org.slug }} activeProps={{ className: activeItem }}>
                        <item.icon />
                        <span>{item.label}</span>
                      </Link>
                    </SidebarMenuButton>
                  ) : vehicle ? (
                    <SidebarMenuButton asChild tooltip={item.label}>
                      <Link
                        to={item.to}
                        params={{ org: org.slug, vehicle: vehicle.slug }}
                        activeProps={{ className: activeItem }}
                      >
                        <item.icon />
                        <span>{item.label}</span>
                      </Link>
                    </SidebarMenuButton>
                  ) : (
                    <SidebarMenuButton disabled tooltip={`${item.label} · add a vehicle first`}>
                      <item.icon />
                      <span>{item.label}</span>
                    </SidebarMenuButton>
                  )}
                  {item.flag === 'web.debug' && (
                    <SidebarMenuBadge className="right-2 px-0">
                      <Badge variant="debug" className="gap-1 text-[10px]">
                        <Bug />
                        Debug
                      </Badge>
                    </SidebarMenuBadge>
                  )}
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </SidebarGroup>
        ))}
      </SidebarContent>

      <SidebarFooter>
        <UserMenu />
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}

function UserMenu() {
  const { data: me } = useSuspenseQuery(meQuery)
  const orgs = useOrgs()
  const current = useOrg()
  const navigate = useNavigate()
  const [creating, setCreating] = useState(false)
  const pendingInvites = useQuery(receivedInvitesQuery).data?.length ?? 0
  const inOrg = useParams({ strict: false, select: (p) => p.org !== undefined })

  const switchTo = (slug: string) =>
    inOrg
      ? navigate({ to: '.', params: (prev) => ({ ...prev, org: slug }) })
      : navigate({ to: '/$org', params: { org: slug } })

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <SidebarMenuButton size="lg" className="data-[state=open]:bg-sidebar-accent">
              <PersonAvatar person={{ ...me, email: me.entity.email }} />
              <div className="grid flex-1 text-left text-sm leading-tight">
                <span className="truncate font-medium">{displayName({ ...me, email: me.entity.email })}</span>
                <span className="truncate text-xs text-muted-foreground">{current.name}</span>
              </div>
              {pendingInvites > 0 && (
                <span
                  className="ml-auto size-2 shrink-0 rounded-full bg-hud"
                  aria-label={`${pendingInvites} pending invites`}
                />
              )}
              <ChevronsUpDown className={pendingInvites > 0 ? undefined : 'ml-auto'} />
            </SidebarMenuButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent className="w-64" side="top" align="start">
            <DropdownMenuLabel className="flex flex-col gap-0.5 font-normal">
              <span className="text-sm font-medium">{displayName({ ...me, email: me.entity.email })}</span>
              <span className="truncate text-xs text-muted-foreground">{me.entity.email}</span>
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuLabel className="text-xs text-muted-foreground">Organizations</DropdownMenuLabel>
            {orgs.map((org) => (
              <DropdownMenuItem key={org.id} selected={org.id === current.id} onSelect={() => switchTo(org.slug)}>
                <OrgMark name={org.name} logoURL={org.logo_url} />
                <span className="flex-1 truncate">{org.name}</span>
              </DropdownMenuItem>
            ))}
            <DropdownMenuItem className="text-muted-foreground" onSelect={() => setCreating(true)}>
              <span className="flex size-6 items-center justify-center rounded-md border border-dashed">
                <Plus />
              </span>
              Create organization
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            {pendingInvites > 0 && (
              <DropdownMenuItem asChild>
                <Link to="/invites">
                  <Mail />
                  <span className="flex-1">Invites</span>
                  <span className="rounded-full bg-hud px-1.5 font-mono text-[11px] leading-4 text-white tabular-nums">
                    {pendingInvites}
                  </span>
                </Link>
              </DropdownMenuItem>
            )}
            <DropdownMenuItem asChild>
              <Link to="/account">
                <UserRound />
                Account settings
              </Link>
            </DropdownMenuItem>
            <DropdownMenuItem
              onSelect={async () => {
                await logout()
                await navigate({ to: '/login' })
              }}
            >
              <LogOut />
              Sign out
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuLabel
              className="text-center font-mono text-xs font-normal text-muted-foreground"
              title={`${buildInfo.commit}${buildInfo.builtAt ? ` · built ${new Date(buildInfo.builtAt).toLocaleString()}` : ''}`}
            >
              <BuildLabel />
            </DropdownMenuLabel>
          </DropdownMenuContent>
        </DropdownMenu>
        <CreateOrgDialog open={creating} onOpenChange={setCreating} />
      </SidebarMenuItem>
    </SidebarMenu>
  )
}

function BuildLabel() {
  switch (buildInfo.environment) {
    case 'release':
      return <>Mapache {buildInfo.version}</>
    case 'staging':
      return (
        <>
          Mapache Staging -{' '}
          <a href={buildInfo.commitUrl} target="_blank" rel="noreferrer" className="text-hud hover:underline">
            {buildInfo.commitShort}
          </a>
        </>
      )
    case 'development':
      return <>Mapache Development</>
  }
}
