import { FileUp } from 'lucide-react'
import { useRef, useState } from 'react'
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
import { useWhileOpen } from '@/hooks/use-while-open'
import {
  dbcProblems,
  useAddCANRevision,
  useCreateCANProposal,
  type CANDatabase,
  type CANProposalDetail,
} from '@/lib/can'
import { formatBytes } from '@/lib/format'
import { cn } from '@/lib/utils'

const maxBytes = 10 * 1024 * 1024

export function ProposeDialog({
  orgID,
  database: current,
  open,
  onOpenChange,
  onProposed,
}: {
  orgID: string
  database: CANDatabase | undefined
  open: boolean
  onOpenChange: (open: boolean) => void
  onProposed: (proposal: CANProposalDetail) => void
}) {
  const database = useWhileOpen(open, current)
  if (!database) return null
  const next = (database.latest_version?.number ?? 0) + 1
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Propose version {next}</DialogTitle>
          <DialogDescription>
            Upload a DBC file for review. It becomes version {next} of {database.name} once it&apos;s merged.
          </DialogDescription>
        </DialogHeader>
        <ProposeForm
          key={open ? 'open' : 'closed'}
          orgID={orgID}
          database={database}
          onCancel={() => onOpenChange(false)}
          onProposed={(proposal) => {
            onOpenChange(false)
            onProposed(proposal)
          }}
        />
      </DialogContent>
    </Dialog>
  )
}

function ProposeForm({
  orgID,
  database,
  onCancel,
  onProposed,
}: {
  orgID: string
  database: CANDatabase
  onCancel: () => void
  onProposed: (proposal: CANProposalDetail) => void
}) {
  const propose = useCreateCANProposal(orgID)
  const [file, setFile] = useState<File | null>(null)
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const tooLarge = file !== null && file.size > maxBytes

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (!file || tooLarge) return
        propose.mutate(
          { databaseID: database.id, file, title: title.trim() || file.name, description },
          { onSuccess: onProposed },
        )
      }}
    >
      <FilePicker
        file={file}
        onChoose={(f) => {
          propose.reset()
          setFile(f)
        }}
      />
      <Field label="Title" hint="What this version changes. Defaults to the file name.">
        <Input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} />
      </Field>
      <Field label="Description" hint="Optional. Context for reviewers.">
        <Textarea value={description} onChange={(e) => setDescription(e.target.value)} maxLength={5000} rows={4} />
      </Field>
      <UploadErrors tooLarge={tooLarge} error={propose.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
        <Button type="submit" disabled={!file || tooLarge || propose.isPending}>
          {propose.isPending ? 'Uploading…' : 'Propose'}
        </Button>
      </DialogFooter>
    </form>
  )
}

export function UpdateFileDialog({
  orgID,
  proposal: current,
  open,
  onOpenChange,
}: {
  orgID: string
  proposal: CANProposalDetail | undefined
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const proposal = useWhileOpen(open, current)
  if (!proposal) return null
  const latest = proposal.latest_version
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Update file</DialogTitle>
          <DialogDescription>
            {latest
              ? `Upload a new file for #${proposal.number}. It's compared with v${latest.number}, the latest version.`
              : `Upload a new file for #${proposal.number}.`}
            {proposal.review_rules.dismiss_stale_approvals && proposal.checks.approved_by.length > 0
              ? ' Existing approvals no longer count once it changes.'
              : ''}
          </DialogDescription>
        </DialogHeader>
        <UpdateFileForm
          key={open ? 'open' : 'closed'}
          orgID={orgID}
          proposal={proposal}
          onDone={() => onOpenChange(false)}
        />
      </DialogContent>
    </Dialog>
  )
}

function UpdateFileForm({
  orgID,
  proposal,
  onDone,
}: {
  orgID: string
  proposal: CANProposalDetail
  onDone: () => void
}) {
  const update = useAddCANRevision(orgID)
  const [file, setFile] = useState<File | null>(null)
  const tooLarge = file !== null && file.size > maxBytes
  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (file && !tooLarge)
          update.mutate({ databaseID: proposal.database_id, number: proposal.number, file }, { onSuccess: onDone })
      }}
    >
      <FilePicker
        file={file}
        onChoose={(f) => {
          update.reset()
          setFile(f)
        }}
      />
      <UploadErrors tooLarge={tooLarge} error={update.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={!file || tooLarge || update.isPending}>
          {update.isPending ? 'Uploading…' : 'Upload'}
        </Button>
      </DialogFooter>
    </form>
  )
}

function FilePicker({ file, onChoose }: { file: File | null; onChoose: (file: File) => void }) {
  const input = useRef<HTMLInputElement>(null)
  const [dragging, setDragging] = useState(false)
  const choose = (chosen: File | undefined) => chosen && onChoose(chosen)
  return (
    <>
      <button
        type="button"
        onClick={() => input.current?.click()}
        onDragOver={(event) => {
          event.preventDefault()
          setDragging(true)
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(event) => {
          event.preventDefault()
          setDragging(false)
          choose(event.dataTransfer.files[0])
        }}
        className={cn(
          'flex w-full flex-col items-center gap-2 rounded-lg border border-dashed bg-panel-raised px-4 py-8 text-center outline-none hover:border-hud/60 focus-visible:ring-[3px] focus-visible:ring-ring/50',
          dragging && 'border-hud',
        )}
      >
        <FileUp className="size-5 text-muted-foreground" />
        {file ? (
          <>
            <span className="font-mono text-sm">{file.name}</span>
            <span className="text-xs text-muted-foreground">{formatBytes(file.size).join(' ')} · choose another</span>
          </>
        ) : (
          <>
            <span className="text-sm font-medium">Choose a DBC file</span>
            <span className="text-xs text-muted-foreground">or drop it here, up to 10 MB</span>
          </>
        )}
      </button>
      <input
        ref={input}
        type="file"
        accept=".dbc"
        className="hidden"
        onChange={(event) => {
          choose(event.target.files?.[0])
          event.target.value = ''
        }}
      />
    </>
  )
}

function UploadErrors({ tooLarge, error }: { tooLarge: boolean; error: unknown }) {
  const problems = dbcProblems(error)
  return (
    <>
      {tooLarge ? <FormError error="DBC files must be at most 10 MB." /> : <FormError error={error} />}
      {problems.length > 1 && (
        <ul className="max-h-40 space-y-1 overflow-y-auto rounded-md border bg-panel-raised p-3 font-mono text-xs">
          {problems.map((p, i) => (
            <li key={i} className="flex gap-3">
              <span className="w-14 shrink-0 text-right text-subtle-foreground tabular-nums">line {p.line}</span>
              <span>{p.message}</span>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}
