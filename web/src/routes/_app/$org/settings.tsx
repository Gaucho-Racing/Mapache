import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { Check, ChevronDown, Ellipsis, KeyRound, Plus } from 'lucide-react'
import { useState } from 'react'
import { PageHeader } from '@/components/app/page-header'
import { Field, FormError } from '@/components/app/form'
import { SlugHint } from '@/components/app/slug-hint'
import { Panel } from '@/components/hud/panel'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { MembersPanel } from '@/components/settings/members-panel'
import { RolesPanel } from '@/components/settings/roles-panel'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useAccess, useOrg } from '@/hooks/use-org'
import { pickVehicle, useVehicles } from '@/hooks/use-vehicle'
import { slugify } from '@/lib/format'
import { useDeleteOrg, useUpdateOrg, type Organization } from '@/lib/core'
import { cn } from '@/lib/utils'
import { serviceAccounts } from '@/mocks/org'

export const Route = createFileRoute('/_app/$org/settings')({
  component: Settings,
})

const sections = [
  { id: 'general', label: 'General' },
  { id: 'members', label: 'Members' },
  { id: 'roles', label: 'Roles' },
  { id: 'service-accounts', label: 'Service accounts' },
  { id: 'danger', label: 'Danger zone' },
]

function Settings() {
  const org = useOrg()
  const access = useAccess(org.id)
  const visible = sections.filter((s) => s.id !== 'danger' || access.can('org.delete'))

  return (
    <>
      <PageHeader title="Settings" scope="org" />

      <div className="mx-auto grid w-full max-w-6xl gap-6 p-4 md:p-6 lg:grid-cols-[12rem_1fr]">
        <nav className="hidden lg:block">
          <ul className="sticky top-20 space-y-0.5">
            {visible.map((s) => (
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

        <div key={org.id} className="min-w-0 space-y-6">
          <General org={org} />
          <MembersPanel org={org} />
          <RolesPanel org={org} />
          <ServiceAccounts />
          <DangerZone org={org} />
        </div>
      </div>
    </>
  )
}

function DefaultVehicleField({ org, editable }: { org: Organization; editable: boolean }) {
  const vehicles = useVehicles()
  const update = useUpdateOrg(org.id)
  const active = vehicles.filter((v) => !v.archived_at)
  const current = active.find((v) => v.id === org.default_vehicle_id)
  const fallback = pickVehicle(org, vehicles)

  return (
    <div className="space-y-1.5">
      <Field label="Default vehicle" hint="Where members land after signing in.">
        <DropdownMenu>
          <DropdownMenuTrigger asChild disabled={!editable || active.length === 0 || update.isPending}>
            <Button variant="outline" className="w-full justify-between font-normal">
              {current?.name ?? (fallback ? `Newest active vehicle (${fallback.name})` : 'No active vehicles')}
              <ChevronDown className="text-muted-foreground" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="w-(--radix-dropdown-menu-trigger-width)">
            <DropdownMenuItem onSelect={() => update.mutate({ default_vehicle_id: '' })}>
              <span className="flex-1">Newest active vehicle</span>
              {!current && <Check className="stroke-3" />}
            </DropdownMenuItem>
            {active.map((v) => (
              <DropdownMenuItem key={v.id} onSelect={() => update.mutate({ default_vehicle_id: v.id })}>
                <span className="flex-1">{v.name}</span>
                {v.id === current?.id && <Check className="stroke-3" />}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      </Field>
      <FormError error={update.error} />
    </div>
  )
}

function General({ org }: { org: Organization }) {
  const access = useAccess(org.id)
  const update = useUpdateOrg(org.id)
  const navigate = useNavigate()
  const editable = access.can('org.update')
  const [name, setName] = useState(org.name)
  const [slug, setSlug] = useState(org.slug)
  const [units, setUnits] = useState<'Imperial' | 'Metric'>('Imperial')
  const dirty = name !== org.name || slug !== org.slug

  return (
    <Panel id="general" title="General" className="scroll-mt-20" bodyClassName="pt-1">
      <form
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault()
          update.mutate(
            { name, slug: slugify(slug) },
            {
              onSuccess: (updated) => {
                if (updated.slug !== org.slug) {
                  void navigate({ to: '.', params: (prev) => ({ ...prev, org: updated.slug }), replace: true })
                }
              },
            },
          )
        }}
      >
        <div className="grid gap-5 md:grid-cols-2">
          <Field label="Organization name">
            <Input
              value={name}
              onChange={(e) => setName(e.target.value)}
              disabled={!editable}
              required
              maxLength={100}
            />
          </Field>
          <Field label="URL slug" hint={<SlugHint value={slug} fallback="Used in links and API paths." />}>
            <Input
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
              disabled={!editable}
              required
              minLength={3}
              maxLength={40}
              className="font-mono"
            />
          </Field>
          <DefaultVehicleField org={org} editable={editable} />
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
        <div className="flex items-center justify-end gap-3">
          <FormError error={update.error} className="mr-auto" />
          {editable && (
            <Button size="sm" type="submit" disabled={!dirty || update.isPending}>
              Save changes
            </Button>
          )}
        </div>
      </form>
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

function DangerZone({ org }: { org: Organization }) {
  const access = useAccess(org.id)
  const remove = useDeleteOrg(org.id)
  const navigate = useNavigate()
  const [confirming, setConfirming] = useState(false)

  if (!access.can('org.delete')) return null

  return (
    <section id="danger" className="scroll-mt-20 rounded-xl border border-destructive/40 bg-panel shadow-xs">
      <div className="flex flex-wrap items-center gap-4 p-4">
        <div className="min-w-0 flex-1 space-y-1">
          <h2 className="text-sm font-semibold">Delete organization</h2>
          <p className="text-sm text-muted-foreground">
            Permanently deletes {org.name}, its vehicles, sessions and all stored telemetry.
          </p>
        </div>
        <Button variant="destructive" size="sm" onClick={() => setConfirming(true)}>
          Delete organization
        </Button>
      </div>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={`Delete ${org.name}?`}
        description="Everyone loses access and its data is gone for good. This can't be undone."
        action="Delete organization"
        confirmText={org.slug}
        onConfirm={async () => {
          await remove.mutateAsync()
          await navigate({ to: '/app' })
        }}
      />
    </section>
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
