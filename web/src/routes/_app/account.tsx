import { useMutation, useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Check, Monitor, Moon, Sun } from 'lucide-react'
import { useState } from 'react'
import { Field, FormError } from '@/components/app/form'
import { ImageUploadButton } from '@/components/app/image-crop-dialog'
import { PageHeader } from '@/components/app/page-header'
import { PersonAvatar } from '@/components/app/person-avatar'
import { Panel } from '@/components/hud/panel'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Segmented } from '@/components/ui/segmented'
import { changePassword } from '@/lib/auth'
import {
  displayName,
  meQuery,
  uploadsQuery,
  useSaveProfile,
  useSaveUnits,
  useSetAvatar,
  type Units,
  type User,
} from '@/lib/core'
import { useTheme } from '@/lib/theme'
import { unitLabels } from '@/lib/units'

export const Route = createFileRoute('/_app/account')({
  component: Account,
})

function Account() {
  const { data: me } = useSuspenseQuery(meQuery)

  return (
    <>
      <PageHeader title="Account" scope="org" />
      <div className="mx-auto w-full max-w-3xl space-y-6 p-4 md:p-6">
        <Profile me={me} />
        <Preferences me={me} />
        <Password email={me.entity.email} />
      </div>
    </>
  )
}

function Profile({ me }: { me: User }) {
  const save = useSaveProfile()
  const [first, setFirst] = useState(me.first_name ?? '')
  const [last, setLast] = useState(me.last_name ?? '')
  const dirty = first !== (me.first_name ?? '') || last !== (me.last_name ?? '')

  return (
    <Panel title="Profile" bodyClassName="pt-1">
      <form
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault()
          save.mutate({ first_name: first, last_name: last })
        }}
      >
        <div className="flex items-center gap-4">
          <PersonAvatar
            person={{ first_name: first, last_name: last, avatar_url: me.avatar_url, email: me.entity.email }}
            className="size-14 rounded-xl"
          />
          <div className="min-w-0 flex-1">
            <div className="truncate font-medium">{displayName({ ...me, email: me.entity.email })}</div>
            <div className="truncate text-sm text-muted-foreground">{me.entity.email}</div>
          </div>
          <AvatarActions me={me} />
        </div>
        <div className="grid gap-5 md:grid-cols-2">
          <Field label="First name">
            <Input value={first} onChange={(e) => setFirst(e.target.value)} required maxLength={100} />
          </Field>
          <Field label="Last name">
            <Input value={last} onChange={(e) => setLast(e.target.value)} required maxLength={100} />
          </Field>
        </div>
        <div className="flex items-center justify-end gap-3">
          <FormError error={save.error} className="mr-auto" />
          {save.isSuccess && !dirty && (
            <span className="flex items-center gap-1.5 text-sm text-muted-foreground">
              <Check className="size-4" /> Saved
            </span>
          )}
          <Button size="sm" type="submit" disabled={!dirty || save.isPending}>
            Save profile
          </Button>
        </div>
      </form>
    </Panel>
  )
}

function AvatarActions({ me }: { me: User }) {
  const { data: uploads } = useQuery(uploadsQuery)
  const setAvatar = useSetAvatar()
  if (!uploads?.images) return null

  return (
    <div className="flex shrink-0 flex-col items-end gap-1.5">
      <div className="flex items-center gap-2">
        {me.avatar_url && (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={setAvatar.isPending}
            onClick={() => setAvatar.mutate(null)}
          >
            Remove
          </Button>
        )}
        <ImageUploadButton
          label={me.avatar_url ? 'Change photo' : 'Upload photo'}
          title="Profile photo"
          description="Drag to position your photo and zoom to fit the circle."
          round
          disabled={setAvatar.isPending}
          onUpload={(image) => setAvatar.mutateAsync(image)}
        />
      </div>
      <FormError error={setAvatar.error} />
    </div>
  )
}

function Password({ email }: { email: string }) {
  const change = useMutation({
    mutationFn: ({ current, next }: { current: string; next: string }) => changePassword(email, current, next),
  })
  const [mismatch, setMismatch] = useState(false)

  return (
    <Panel title="Password" bodyClassName="pt-1">
      <form
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault()
          const form = event.currentTarget
          const data = new FormData(form)
          const next = String(data.get('next'))
          if (next !== String(data.get('confirm'))) {
            setMismatch(true)
            return
          }
          setMismatch(false)
          change.mutate({ current: String(data.get('current')), next }, { onSuccess: () => form.reset() })
        }}
      >
        <p className="text-sm text-muted-foreground">Changing your password signs you out everywhere else.</p>
        <div className="grid gap-5 md:grid-cols-3">
          <Field label="Current password">
            <Input name="current" type="password" autoComplete="current-password" required />
          </Field>
          <Field label="New password">
            <Input name="next" type="password" autoComplete="new-password" required minLength={8} maxLength={256} />
          </Field>
          <Field label="Confirm new password">
            <Input name="confirm" type="password" autoComplete="new-password" required />
          </Field>
        </div>
        <div className="flex items-center justify-end gap-3">
          {mismatch ? (
            <p role="alert" className="mr-auto text-sm text-status-critical">
              The new passwords don't match.
            </p>
          ) : (
            <FormError error={change.error} className="mr-auto" />
          )}
          {change.isSuccess && (
            <span className="flex items-center gap-1.5 text-sm text-muted-foreground">
              <Check className="size-4" /> Password changed
            </span>
          )}
          <Button size="sm" type="submit" disabled={change.isPending}>
            Change password
          </Button>
        </div>
      </form>
    </Panel>
  )
}

function Preferences({ me }: { me: User }) {
  const { theme, setTheme } = useTheme()
  const save = useSaveUnits()
  const value: Units | 'org' = me.units ?? 'org'
  return (
    <Panel title="Preferences" bodyClassName="pt-1">
      <div className="space-y-3">
        <Field label="Appearance" hint="Saved on this device.">
          <Segmented
            label="Appearance"
            value={theme}
            options={[
              { value: 'dark', label: 'Dark', icon: Moon },
              { value: 'light', label: 'Light', icon: Sun },
              { value: 'system', label: 'System', icon: Monitor },
            ]}
            onChange={setTheme}
            className="max-w-md"
          />
        </Field>
        <Field label="Units" hint="Speed, distance and altitude everywhere you look.">
          <Segmented
            label="Units"
            value={value}
            options={[
              { value: 'org', label: 'Organization’s' },
              { value: 'metric', label: unitLabels.metric },
              { value: 'imperial', label: unitLabels.imperial },
            ]}
            onChange={(next) => save.mutate(next === 'org' ? null : next)}
            disabled={save.isPending || me.first_name === null}
            className="max-w-md"
          />
        </Field>
        {me.first_name === null && <p className="text-sm text-muted-foreground">Save your profile first.</p>}
        <FormError error={save.error} />
      </div>
    </Panel>
  )
}
