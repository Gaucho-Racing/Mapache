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
import { useWhileOpen } from '@/hooks/use-while-open'
import { dbcProblems, useUploadCANVersion, type CANDatabase, type CANVersionDetail } from '@/lib/can'
import { formatBytes } from '@/lib/format'
import { cn } from '@/lib/utils'

const maxBytes = 10 * 1024 * 1024

export function UploadDBCDialog({
  orgID,
  database: current,
  open,
  onOpenChange,
  onUploaded,
}: {
  orgID: string
  database: CANDatabase | undefined
  open: boolean
  onOpenChange: (open: boolean) => void
  onUploaded?: (version: CANVersionDetail) => void
}) {
  const database = useWhileOpen(open, current)
  if (!database) return null
  const next = (database.latest_version?.number ?? 0) + 1
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Upload version {next}</DialogTitle>
          <DialogDescription>
            Add a DBC file to {database.name}. Earlier versions are kept, and vehicles keep the version they use until
            you change it.
          </DialogDescription>
        </DialogHeader>
        <UploadForm
          key={open ? 'open' : 'closed'}
          orgID={orgID}
          database={database}
          onCancel={() => onOpenChange(false)}
          onUploaded={(version) => {
            onOpenChange(false)
            onUploaded?.(version)
          }}
        />
      </DialogContent>
    </Dialog>
  )
}

function UploadForm({
  orgID,
  database,
  onCancel,
  onUploaded,
}: {
  orgID: string
  database: CANDatabase
  onCancel: () => void
  onUploaded: (version: CANVersionDetail) => void
}) {
  const upload = useUploadCANVersion(orgID)
  const input = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<File | null>(null)
  const [note, setNote] = useState('')
  const [dragging, setDragging] = useState(false)
  const tooLarge = file !== null && file.size > maxBytes
  const problems = dbcProblems(upload.error)

  const choose = (chosen: File | undefined) => {
    if (!chosen) return
    upload.reset()
    setFile(chosen)
  }

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (file && !tooLarge) upload.mutate({ databaseID: database.id, file, note }, { onSuccess: onUploaded })
      }}
    >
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
      <Field label="Note" hint="Optional. What changed in this version.">
        <Input value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} />
      </Field>
      {tooLarge ? <FormError error="DBC files must be at most 10 MB." /> : <FormError error={upload.error} />}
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
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
        <Button type="submit" disabled={!file || tooLarge || upload.isPending}>
          {upload.isPending ? 'Uploading…' : 'Upload'}
        </Button>
      </DialogFooter>
    </form>
  )
}
