import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { Field, FormError } from '@/components/app/form'
import { slugify } from '@/lib/format'
import { SlugHint } from '@/components/app/slug-hint'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { useCreateOrg } from '@/lib/core'

export function CreateOrgDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const create = useCreateOrg()
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [slug, setSlug] = useState<string | null>(null)

  const close = (next: boolean) => {
    onOpenChange(next)
    if (!next) {
      setName('')
      setSlug(null)
      create.reset()
    }
  }

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Create organization</DialogTitle>
          <DialogDescription>You'll be its owner, and can invite your team from settings.</DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            create.mutate(
              { name, slug: slugify(slug ?? name) },
              {
                onSuccess: (org) => {
                  close(false)
                  void navigate({ to: '/$org', params: { org: org.slug } })
                },
              },
            )
          }}
        >
          <Field label="Name">
            <Input value={name} onChange={(e) => setName(e.target.value)} required autoFocus maxLength={100} />
          </Field>
          <Field
            label="URL slug"
            hint={<SlugHint value={slug ?? slugify(name)} fallback="Lowercase letters, numbers, and hyphens." />}
          >
            <Input
              value={slug ?? slugify(name)}
              onChange={(e) => setSlug(e.target.value)}
              required
              minLength={3}
              maxLength={40}
              className="font-mono"
            />
          </Field>
          <FormError error={create.error} />
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => close(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={create.isPending}>
              Create
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
