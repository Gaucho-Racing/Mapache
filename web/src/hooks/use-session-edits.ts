import { toast } from 'sonner'
import { errorMessage } from '@/lib/api'
import {
  sessionTitle,
  useCreateSession,
  useDismissSession,
  useMergeSessions,
  useResetSession,
  useSplitSession,
  useUpdateSession,
  type VehicleSession,
} from '@/lib/sessions'

const iso = (ms: number) => new Date(ms).toISOString()

// One toast at a time: only the latest edit can be undone, since undoing an
// older one would act on sessions a later edit already changed.
const undoToast = 'session-edit'

// useSessionEdits runs direct timeline edits, each followed by a toast that
// can undo it. Undo replays the inverse edit, so a session detection owned
// goes back to detection rather than staying locked.
export function useSessionEdits(orgId: string, vehicleId: string) {
  const create = useCreateSession(orgId, vehicleId)
  const update = useUpdateSession(orgId, vehicleId)
  const split = useSplitSession(orgId, vehicleId)
  const merge = useMergeSessions(orgId, vehicleId)
  const dismiss = useDismissSession(orgId, vehicleId)
  const reset = useResetSession(orgId, vehicleId)

  const run = async <T>(
    work: () => Promise<T>,
    message: (result: T) => string,
    undo: (result: T) => Promise<unknown>,
  ) => {
    try {
      const result = await work()
      toast(message(result), {
        id: undoToast,
        duration: 10_000,
        action: {
          label: 'Undo',
          onClick: () => void undo(result).catch((error: unknown) => toast.error(errorMessage(error))),
        },
      })
      return result
    } catch (error) {
      toast.error(errorMessage(error), { id: undoToast })
      return null
    }
  }

  const restore = async (original: VehicleSession, current: VehicleSession = original) => {
    const restored = await update.mutateAsync({
      id: current.id,
      name: original.name,
      started_at: original.started_at,
      ended_at: original.ended_at,
    })
    const detected = original.origin === 'inferred' && !original.locked && current.origin === 'inferred'
    return detected ? reset.mutateAsync(current.id) : restored
  }

  return {
    retime: (session: VehicleSession, from: number, to: number) =>
      run(
        () => update.mutateAsync({ id: session.id, started_at: iso(from), ended_at: iso(to) }),
        (s) => `Retimed ${sessionTitle(s)}`,
        () => restore(session),
      ),

    split: (session: VehicleSession, at: number) =>
      run(
        () => split.mutateAsync({ id: session.id, at: iso(at) }),
        () => `Split ${sessionTitle(session)}`,
        async ([first, second]) => {
          return restore(session, await merge.mutateAsync({ id: first.id, other: second.id }))
        },
      ),

    merge: (a: VehicleSession, b: VehicleSession) => {
      const [earlier, later] = Date.parse(a.started_at) <= Date.parse(b.started_at) ? [a, b] : [b, a]
      return run(
        () => merge.mutateAsync({ id: earlier.id, other: later.id }),
        (s) => `Merged into ${sessionTitle(s)}`,
        async (merged) => {
          const [first, second] = await split.mutateAsync({ id: merged.id, at: later.started_at })
          await Promise.all([restore(earlier, first), restore(later, second)])
        },
      )
    },

    create: (from: number, to: number) =>
      run(
        () => create.mutateAsync({ started_at: iso(from), ended_at: iso(to) }),
        (s) => `Added ${sessionTitle(s)}`,
        (s) => dismiss.mutateAsync(s.id),
      ),

    remove: (session: VehicleSession) =>
      run(
        () => dismiss.mutateAsync(session.id),
        () => `Removed ${sessionTitle(session)}`,
        () =>
          session.origin === 'manual'
            ? create.mutateAsync({ name: session.name, started_at: session.started_at, ended_at: session.ended_at })
            : reset.mutateAsync(session.id).then((s) => (session.locked ? restore(session, s) : s)),
      ),
  }
}
