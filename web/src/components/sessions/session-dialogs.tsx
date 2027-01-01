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
  sessionTitle,
  toLocalInput,
  useCreateSession,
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
