import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { PageHeader } from '@/components/app/page-header'
import { Field, FormError } from '@/components/app/form'
import { ImageUploadButton } from '@/components/app/image-crop-dialog'
import { OrgMark } from '@/components/app/person-avatar'
import { SlugHint } from '@/components/app/slug-hint'
import { ReviewRulesDialog } from '@/components/can/review-rules-dialog'
import { SettingRow } from '@/components/app/setting-row'
import { Panel } from '@/components/hud/panel'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { InviteCodesPanel } from '@/components/settings/invite-codes-panel'
import { MembersPanel } from '@/components/settings/members-panel'
import { RolesPanel } from '@/components/settings/roles-panel'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Segmented } from '@/components/ui/segmented'
import { useAccess, useOrg } from '@/hooks/use-org'
import { slugify } from '@/lib/format'
import { canReviewRulesQuery, describeRules } from '@/lib/can'
import { uploadsQuery, useDeleteOrg, useSetOrgLogo, useUpdateOrg, type Organization, type Units } from '@/lib/core'
import { unitLabels } from '@/lib/units'

export const Route = createFileRoute('/_app/$org/settings')({
  component: Settings,
})

const sections = [
  { id: 'general', label: 'General' },
  { id: 'members', label: 'Members' },
  { id: 'invite-codes', label: 'Invite codes' },
  { id: 'roles', label: 'Roles' },
  { id: 'can-databases', label: 'CAN Databases' },
  { id: 'danger', label: 'Danger zone' },
]

function Settings() {
  const org = useOrg()
  const access = useAccess(org.id)
  const visible = sections.filter(
    (s) => (s.id !== 'danger' || access.can('org.delete')) && (s.id !== 'invite-codes' || access.can('members.invite')),
  )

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
          <InviteCodesPanel org={org} />
          <RolesPanel org={org} />
          <CANReviewPanel org={org} />
          <DangerZone org={org} />
        </div>
      </div>
    </>
  )
}

function General({ org }: { org: Organization }) {
  const access = useAccess(org.id)
  const update = useUpdateOrg(org.id)
  const navigate = useNavigate()
  const editable = access.can('org.update')
  const [name, setName] = useState(org.name)
  const [slug, setSlug] = useState(org.slug)
  const [units, setUnits] = useState<Units>(org.units)
  const dirty = name !== org.name || slug !== org.slug || units !== org.units

  return (
    <Panel id="general" title="General" className="scroll-mt-20" bodyClassName="pt-1">
      <form
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault()
          update.mutate(
            { name, slug: slugify(slug), units },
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
        <OrgLogo org={org} editable={editable} />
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
          <Field label="Units" hint="Speed, distance, and altitude, unless a member picks their own.">
            <Segmented
              label="Units"
              value={units}
              options={[
                { value: 'metric', label: unitLabels.metric },
                { value: 'imperial', label: unitLabels.imperial },
              ]}
              onChange={setUnits}
              disabled={!editable}
            />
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

function OrgLogo({ org, editable }: { org: Organization; editable: boolean }) {
  const { data: uploads } = useQuery(uploadsQuery)
  const setLogo = useSetOrgLogo(org.id)
  const canUpload = editable && uploads?.images

  return (
    <div className="flex items-center gap-4">
      <OrgMark name={org.name} logoURL={org.logo_url} className="size-14 rounded-xl text-base" />
      <div className="min-w-0 flex-1">
        <div className="text-sm font-medium">Logo</div>
        <div className="truncate text-xs text-muted-foreground">Shown in the sidebar and on invites.</div>
        <FormError error={setLogo.error} className="mt-1" />
      </div>
      {canUpload && (
        <div className="flex shrink-0 items-center gap-2">
          {org.logo_url && (
            <Button
              type="button"
              size="sm"
              variant="ghost"
              disabled={setLogo.isPending}
              onClick={() => setLogo.mutate(null)}
            >
              Remove
            </Button>
          )}
          <ImageUploadButton
            label={org.logo_url ? 'Change logo' : 'Upload logo'}
            title="Organization logo"
            description="Drag to position the logo and zoom to fit the square."
            disabled={setLogo.isPending}
            onUpload={(image) => setLogo.mutateAsync(image)}
          />
        </div>
      )}
    </div>
  )
}

function CANReviewPanel({ org }: { org: Organization }) {
  const access = useAccess(org.id)
  const rules = useQuery(canReviewRulesQuery(org.id))
  const [editing, setEditing] = useState(false)
  const r = rules.data
  const details = r
    ? [
        r.dismiss_stale_approvals ? 'updates dismiss approvals' : 'approvals survive updates',
        r.require_up_to_date ? 'must be up to date' : 'may be out of date',
      ].join(', ')
    : ''

  return (
    <Panel id="can-databases" title="CAN Databases" className="scroll-mt-20" bodyClassName="px-0 pb-0">
      <div className="border-t">
        <SettingRow title="Default review rules" description={r ? `${describeRules(r)}; ${details}.` : 'Loading…'}>
          {access.can('can.bypass') && (
            <Button variant="outline" size="sm" disabled={!r} onClick={() => setEditing(true)}>
              Edit
            </Button>
          )}
        </SettingRow>
      </div>
      {r && <ReviewRulesDialog orgID={org.id} rules={r} open={editing} onOpenChange={setEditing} />}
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
          <p className="text-sm text-muted-foreground">Permanently delete this organization and its data.</p>
        </div>
        <Button variant="destructive" size="sm" onClick={() => setConfirming(true)}>
          Delete organization
        </Button>
      </div>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={`Delete ${org.name}?`}
        description="Everyone loses access, and its vehicles and all stored telemetry are gone for good. This can't be undone."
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
