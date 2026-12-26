import { useState } from 'react'
import { Field, FormError } from '@/components/app/form'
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
import { useWhileOpen } from '@/hooks/use-while-open'
import {
  fromLocalInput,
  sessionTimes,
  sessionTitle,
  toLocalInput,
  useCreateSession,
  useMergeSessions,
  useSplitSession,
  useUpdateSession,
  type VehicleSession,
} from '@/lib/sessions'

type Scope = { orgId: string; vehicleId: string }

export function SessionDialog({
  scope,
  session: current,
  open,
  onOpenChange,
}: {
  scope: Scope
  session?: VehicleSession
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const session = useWhileOpen(open, current)
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{session ? `Edit ${sessionTitle(session)}` : 'Add session'}</DialogTitle>
          <DialogDescription>
            {session
              ? 'Changing its start or end stops detection from moving it.'
              : 'Mark a stretch of this car’s data as a session.'}
          </DialogDescription>
        </DialogHeader>
        {open && (
          <SessionForm key={session?.id ?? 'new'} scope={scope} session={session} onDone={() => onOpenChange(false)} />
        )}
      </DialogContent>
    </Dialog>
  )
}

function SessionForm({ scope, session, onDone }: { scope: Scope; session?: VehicleSession; onDone: () => void }) {
  const create = useCreateSession(scope.orgId, scope.vehicleId)
  const update = useUpdateSession(scope.orgId, scope.vehicleId)
  const mutation = session ? update : create
  const [name, setName] = useState(session?.name ?? '')
  const [start, setStart] = useState(() => toLocalInput(session?.started_at ?? new Date().toISOString()))
  const [end, setEnd] = useState(() => toLocalInput(session?.ended_at ?? new Date().toISOString()))

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        const input = { name, started_at: fromLocalInput(start), ended_at: fromLocalInput(end) }
        if (session) update.mutate({ id: session.id, ...input }, { onSuccess: onDone })
        else create.mutate(input, { onSuccess: onDone })
      }}
    >
      <Field label="Name" hint="Leave empty to name it after its date.">
        <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={100} autoFocus />
      </Field>
      <div className="grid gap-3 sm:grid-cols-2">
        <Field label="Start">
          <Input type="datetime-local" step={1} value={start} onChange={(e) => setStart(e.target.value)} required />
        </Field>
        <Field label="End">
          <Input type="datetime-local" step={1} value={end} onChange={(e) => setEnd(e.target.value)} required />
        </Field>
      </div>
      <FormError error={mutation.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={mutation.isPending}>
          {session ? 'Save' : 'Add session'}
        </Button>
      </DialogFooter>
    </form>
  )
}

export function SplitDialog({
  scope,
  session: current,
  at,
  onOpenChange,
}: {
  scope: Scope
  session: VehicleSession | null
  at?: string
  onOpenChange: (open: boolean) => void
}) {
  const open = current !== null
  const session = useWhileOpen(open, current)
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        {session && (
          <>
            <DialogHeader>
              <DialogTitle>Split {sessionTitle(session)}</DialogTitle>
              <DialogDescription>
                Cut it in two at a moment between {sessionTimes(session)}. Detection stops moving both halves.
              </DialogDescription>
            </DialogHeader>
            <SplitForm key={session.id} scope={scope} session={session} at={at} onDone={() => onOpenChange(false)} />
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}

function SplitForm({
  scope,
  session,
  at: initial,
  onDone,
}: {
  scope: Scope
  session: VehicleSession
  at?: string
  onDone: () => void
}) {
  const split = useSplitSession(scope.orgId, scope.vehicleId)
  const middle = new Date((Date.parse(session.started_at) + Date.parse(session.ended_at)) / 2).toISOString()
  const [at, setAt] = useState(toLocalInput(initial ?? middle))
  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        split.mutate({ id: session.id, at: fromLocalInput(at) }, { onSuccess: onDone })
      }}
    >
      <Field label="Split at">
        <Input type="datetime-local" step={1} value={at} onChange={(e) => setAt(e.target.value)} required autoFocus />
      </Field>
      <FormError error={split.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={split.isPending}>
          Split
        </Button>
      </DialogFooter>
    </form>
  )
}

export function MergeDialog({
  scope,
  session: current,
  candidates,
  onOpenChange,
  onMerged,
}: {
  scope: Scope
  session: VehicleSession | null
  candidates: VehicleSession[]
  onOpenChange: (open: boolean) => void
  onMerged?: (merged: VehicleSession) => void
}) {
  const open = current !== null
  const session = useWhileOpen(open, current)
  const merge = useMergeSessions(scope.orgId, scope.vehicleId)
  const close = (next: boolean) => {
    onOpenChange(next)
    if (!next) merge.reset()
  }
  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="sm:max-w-md">
        {session && (
          <>
            <DialogHeader>
              <DialogTitle>Merge {sessionTitle(session)}</DialogTitle>
              <DialogDescription>
                Join it with a neighbor into one session covering both and the time between them.
              </DialogDescription>
            </DialogHeader>
            <div className="space-y-2">
              {candidates.length === 0 && (
                <p className="text-sm text-muted-foreground">No other sessions are close enough to merge.</p>
              )}
              {candidates.map((c) => (
                <button
                  key={c.id}
                  type="button"
                  disabled={merge.isPending}
                  onClick={() =>
                    merge.mutate(
                      { id: session.id, other: c.id },
                      {
                        onSuccess: (merged) => {
                          close(false)
                          onMerged?.(merged)
                        },
                      },
                    )
                  }
                  className="flex w-full items-center justify-between gap-3 rounded-lg border bg-panel-raised px-3 py-2 text-left text-sm hover:border-hud disabled:opacity-50"
                >
                  <span className="font-medium">{sessionTitle(c)}</span>
                  <span className="font-mono text-xs text-muted-foreground">{sessionTimes(c)}</span>
                </button>
              ))}
            </div>
            <FormError error={merge.error} />
            <div className="flex justify-end">
              <Button type="button" variant="ghost" onClick={() => close(false)}>
                Cancel
              </Button>
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
