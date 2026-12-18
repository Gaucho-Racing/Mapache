import { useState, type ReactNode } from 'react'
import { FormError } from '@/components/app/form'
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

type ConfirmDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  description: ReactNode
  action: string
  onConfirm: () => Promise<unknown>
  // When set, the action stays disabled until this text is typed.
  confirmText?: string
}

export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  action,
  onConfirm,
  confirmText,
}: ConfirmDialogProps) {
  const [typed, setTyped] = useState('')
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<unknown>(null)

  const close = (next: boolean) => {
    onOpenChange(next)
    if (!next) {
      setTyped('')
      setError(null)
    }
  }

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {confirmText && (
          <label className="block space-y-1.5">
            <span className="text-sm">
              Type <span className="font-mono font-medium">{confirmText}</span> to confirm.
            </span>
            <Input value={typed} onChange={(e) => setTyped(e.target.value)} className="font-mono" autoFocus />
          </label>
        )}
        <FormError error={error} />
        <DialogFooter>
          <Button variant="ghost" onClick={() => close(false)}>
            Cancel
          </Button>
          <Button
            variant="destructive"
            disabled={pending || (confirmText !== undefined && typed !== confirmText)}
            onClick={async () => {
              setPending(true)
              setError(null)
              try {
                await onConfirm()
                close(false)
              } catch (err) {
                setError(err)
              } finally {
                setPending(false)
              }
            }}
          >
            {action}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
