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
import { Textarea } from '@/components/ui/textarea'
import { useUpdateCANProposal, type CANProposalDetail } from '@/lib/can'

export function ProposalEditDialog({
  orgID,
  proposal,
  open,
  onOpenChange,
}: {
  orgID: string
  proposal: CANProposalDetail
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Edit #{proposal.number}</DialogTitle>
          <DialogDescription>The title becomes the version&apos;s note when it&apos;s merged.</DialogDescription>
        </DialogHeader>
        {open && <EditForm orgID={orgID} proposal={proposal} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function EditForm({ orgID, proposal, onDone }: { orgID: string; proposal: CANProposalDetail; onDone: () => void }) {
  const update = useUpdateCANProposal(orgID)
  const [title, setTitle] = useState(proposal.title)
  const [description, setDescription] = useState(proposal.description)
  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        update.mutate(
          { databaseID: proposal.database_id, number: proposal.number, title, description },
          { onSuccess: onDone },
        )
      }}
    >
      <Field label="Title">
        <Input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} required />
      </Field>
      <Field label="Description">
        <Textarea value={description} onChange={(e) => setDescription(e.target.value)} maxLength={5000} rows={5} />
      </Field>
      <FormError error={update.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={update.isPending || !title.trim()}>
          {update.isPending ? 'Saving…' : 'Save'}
        </Button>
      </DialogFooter>
    </form>
  )
}
