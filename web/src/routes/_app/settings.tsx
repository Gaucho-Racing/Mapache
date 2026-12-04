import { createFileRoute } from '@tanstack/react-router'
import { Check, ChevronDown, Ellipsis, KeyRound, Plus, UserPlus } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { PageHeader } from '@/components/app/page-header'
import { Panel } from '@/components/hud/panel'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { cn } from '@/lib/utils'
import { invites, members, organization, serviceAccounts, type Role } from '@/mocks/org'
import { vehicles } from '@/mocks/vehicles'

export const Route = createFileRoute('/_app/settings')({
  component: Settings,
})

const sections = [
  { id: 'general', label: 'General' },
  { id: 'members', label: 'Members' },
  { id: 'service-accounts', label: 'Service accounts' },
  { id: 'danger', label: 'Danger zone' },
]

const roles: Role[] = ['Owner', 'Admin', 'Engineer', 'Viewer']

function Settings() {
  return (
    <>
      <PageHeader title="Settings" scope="org" />

      <div className="mx-auto grid w-full max-w-6xl gap-6 p-4 md:p-6 lg:grid-cols-[12rem_1fr]">
        <nav className="hidden lg:block">
          <ul className="sticky top-20 space-y-0.5">
            {sections.map((s) => (
              <li key={s.id}>
                <a
                  href={`#${s.id}`}
                  className="block rounded-md px-2 py-1.5 text-sm text-muted-foreground hover:bg-muted hover:text-foreground"
                >
                  {s.label}
                </a>
              </li>
            ))}
          </ul>
        </nav>

        <div className="min-w-0 space-y-6">
          <General />
          <Members />
          <ServiceAccounts />
          <DangerZone />
        </div>
      </div>
    </>
  )
}

function General() {
  const [units, setUnits] = useState<'Imperial' | 'Metric'>('Imperial')
  const [defaultVehicle, setDefaultVehicle] = useState(vehicles[0])

  return (
    <Panel id="general" title="General" className="scroll-mt-20" bodyClassName="space-y-5 pt-1">
      <div className="grid gap-5 md:grid-cols-2">
        <Field label="Organization name">
          <Input defaultValue={organization.name} />
        </Field>
        <Field label="URL slug" hint="Used in links and API paths.">
          <Input defaultValue={organization.slug} className="font-mono" />
        </Field>
        <Field label="Default vehicle" hint="Where members land after signing in.">
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" className="w-full justify-between font-normal">
                {defaultVehicle.name} · {defaultVehicle.season}
                <ChevronDown className="text-muted-foreground" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-(--radix-dropdown-menu-trigger-width)">
              {vehicles
                .filter((v) => v.status !== 'archived')
                .map((v) => (
                  <DropdownMenuItem key={v.id} onSelect={() => setDefaultVehicle(v)}>
                    <span className="flex-1">
                      {v.name} · {v.season}
                    </span>
                    {v.id === defaultVehicle.id && <Check className="stroke-3" />}
                  </DropdownMenuItem>
                ))}
            </DropdownMenuContent>
          </DropdownMenu>
        </Field>
        <Field label="Units" hint="Applies to speed, distance and pressure.">
          <div className="flex h-9 rounded-md border p-0.5">
            {(['Imperial', 'Metric'] as const).map((u) => (
              <button
                key={u}
                type="button"
                aria-pressed={units === u}
                onClick={() => setUnits(u)}
                className={cn(
                  'flex-1 rounded-sm text-sm text-muted-foreground outline-none hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50',
                  units === u && 'bg-muted font-medium text-foreground',
                )}
              >
                {u}
              </button>
            ))}
          </div>
        </Field>
      </div>
      <div className="flex justify-end">
        <Button size="sm">Save changes</Button>
      </div>
    </Panel>
  )
}

function Members() {
  return (
    <Panel
      id="members"
      title="Members"
      meta={`${members.length} members · ${invites.length} pending`}
      className="scroll-mt-20"
      bodyClassName="px-0 pb-0"
    >
      <div className="flex flex-wrap gap-2 px-4 pb-4">
        <Input placeholder="Email address" type="email" className="h-8 min-w-48 flex-1" />
        <RoleMenu value="Engineer" variant="outline" />
        <Button size="sm">
          <UserPlus />
          Invite
        </Button>
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Member</TableHead>
            <TableHead>Subteam</TableHead>
            <TableHead>Role</TableHead>
            <TableHead>Last active</TableHead>
            <TableHead className="w-10" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {members.map((m) => (
            <TableRow key={m.email}>
              <TableCell>
                <div className="flex items-center gap-3">
                  <Avatar className="size-8 rounded-lg">
                    <AvatarFallback className="rounded-lg text-xs">{m.initials}</AvatarFallback>
                  </Avatar>
                  <div>
                    <div className="font-medium">{m.name}</div>
                    <div className="text-xs text-muted-foreground">{m.email}</div>
                  </div>
                </div>
              </TableCell>
              <TableCell className="text-muted-foreground">{m.subteam}</TableCell>
              <TableCell>
                {m.role === 'Owner' ? <span className="px-2.5 text-sm">Owner</span> : <RoleMenu value={m.role} />}
              </TableCell>
              <TableCell className="text-muted-foreground">{m.lastActive}</TableCell>
              <TableCell>
                <RowMenu items={['Remove from organization']} />
              </TableCell>
            </TableRow>
          ))}
          {invites.map((invite) => (
            <TableRow key={invite.email}>
              <TableCell>
                <div className="flex items-center gap-3">
                  <span className="flex size-8 items-center justify-center rounded-lg border border-dashed text-muted-foreground">
                    <UserPlus className="size-3.5" />
                  </span>
                  <div>
                    <div className="text-muted-foreground">{invite.email}</div>
                    <div className="text-xs text-subtle-foreground">Invited {invite.sent}</div>
                  </div>
                </div>
              </TableCell>
              <TableCell />
              <TableCell>
                <span className="px-2.5 text-sm text-muted-foreground">{invite.role}</span>
              </TableCell>
              <TableCell>
                <Badge variant="outline">Pending</Badge>
              </TableCell>
              <TableCell>
                <RowMenu items={['Resend invite', 'Revoke invite']} />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </Panel>
  )
}

function ServiceAccounts() {
  return (
    <Panel
      id="service-accounts"
      title="Service accounts"
      meta={`${serviceAccounts.length} accounts`}
      actions={
        <Button variant="outline" size="xs">
          <Plus />
          New
        </Button>
      }
      className="scroll-mt-20"
      bodyClassName="px-0 pb-0"
    >
      <p className="px-4 pb-3 text-sm text-muted-foreground">
        Non-human identities for car uplinks and integrations. They authenticate with access tokens and never have a
        password.
      </p>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            <TableHead>Entity ID</TableHead>
            <TableHead>Created</TableHead>
            <TableHead>Last used</TableHead>
            <TableHead className="w-10" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {serviceAccounts.map((sa) => (
            <TableRow key={sa.id}>
              <TableCell>
                <div className="flex items-center gap-3">
                  <span className="flex size-8 items-center justify-center rounded-lg border bg-panel-raised">
                    <KeyRound className="size-3.5 text-muted-foreground" />
                  </span>
                  <div>
                    <div className="font-mono text-[13px]">{sa.name}</div>
                    <div className="text-xs text-muted-foreground">{sa.description}</div>
                  </div>
                </div>
              </TableCell>
              <TableCell className="font-mono text-xs text-muted-foreground">
                {sa.id.slice(0, 12)}…{sa.id.slice(-4)}
              </TableCell>
              <TableCell className="text-muted-foreground">{sa.created}</TableCell>
              <TableCell className="text-muted-foreground">{sa.lastUsed}</TableCell>
              <TableCell>
                <RowMenu items={['Issue token', 'Revoke all sessions', 'Delete']} />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </Panel>
  )
}

function DangerZone() {
  return (
    <section id="danger" className="scroll-mt-20 rounded-xl border border-destructive/40 bg-panel shadow-xs">
      <div className="flex flex-wrap items-center gap-4 p-4">
        <div className="min-w-0 flex-1 space-y-1">
          <h2 className="text-sm font-semibold">Delete organization</h2>
          <p className="text-sm text-muted-foreground">
            Permanently deletes {organization.name}, its vehicles, sessions and all stored telemetry.
          </p>
        </div>
        <Button variant="destructive" size="sm">
          Delete organization
        </Button>
      </div>
    </section>
  )
}

function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="block space-y-1.5">
      <span className="text-sm font-medium">{label}</span>
      {children}
      {hint && <span className="block text-xs text-muted-foreground">{hint}</span>}
    </label>
  )
}

function RoleMenu({ value, variant = 'ghost' }: { value: Role; variant?: 'ghost' | 'outline' }) {
  const [role, setRole] = useState(value)
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant={variant} size="sm" className="font-normal">
          {role}
          <ChevronDown className="text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-40">
        {roles
          .filter((r) => r !== 'Owner')
          .map((r) => (
            <DropdownMenuItem key={r} onSelect={() => setRole(r)}>
              <span className="flex-1">{r}</span>
              {r === role && <Check className="stroke-3" />}
            </DropdownMenuItem>
          ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function RowMenu({ items }: { items: string[] }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon-sm" aria-label="More actions">
          <Ellipsis />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-48">
        {items.map((item) => (
          <DropdownMenuItem key={item}>{item}</DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
