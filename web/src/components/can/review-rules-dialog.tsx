import { Minus, Plus } from 'lucide-react'
import { useState } from 'react'
import { FormError } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Segmented } from '@/components/ui/segmented'
import {
  useSetCANDatabaseReviewRules,
  useSetOrgCANReviewRules,
  type CANReviewRules,
  type CANReviewRulesInput,
} from '@/lib/can'

const maxApprovals = 10

// ReviewRulesDialog edits the organization's default rules, or with a
// database, that database's own rules or its choice to follow the default.
export function ReviewRulesDialog({
  orgID,
  database,
  rules,
  orgRules,
  open,
  onOpenChange,
}: {
  orgID: string
  database?: { id: string; name: string }
  rules: CANReviewRules
  orgRules?: CANReviewRules
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{database ? `Review rules for ${database.name}` : 'Default review rules'}</DialogTitle>
          <DialogDescription>
            {database
              ? 'Decide when a proposed version can be merged. People who can bypass review rules can always merge.'
              : 'The default for every CAN Database in this organization. A database can set its own rules instead. People who can bypass review rules can always merge.'}
          </DialogDescription>
        </DialogHeader>
        {open && (
          <RulesForm
            orgID={orgID}
            database={database}
            rules={rules}
            orgRules={orgRules}
            onDone={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

function RulesForm({
  orgID,
  database,
  rules,
  orgRules,
  onDone,
}: {
  orgID: string
  database?: { id: string; name: string }
  rules: CANReviewRules
  orgRules?: CANReviewRules
  onDone: () => void
}) {
  const setOrg = useSetOrgCANReviewRules(orgID)
  const setDatabase = useSetCANDatabaseReviewRules(orgID)
  const [inherit, setInherit] = useState(!!database && rules.source !== 'database')
  const [draft, setDraft] = useState<CANReviewRulesInput>({
    required_approvals: rules.required_approvals,
    dismiss_stale_approvals: rules.dismiss_stale_approvals,
    require_up_to_date: rules.require_up_to_date,
  })
  const pending = setOrg.isPending || setDatabase.isPending
  const error = setOrg.error ?? setDatabase.error
  const shown = inherit && orgRules ? orgRules : draft

  const save = () => {
    if (!database) setOrg.mutate(draft, { onSuccess: onDone })
    else setDatabase.mutate({ databaseID: database.id, rules: inherit ? null : draft }, { onSuccess: onDone })
  }

  return (
    <form
      className="space-y-5"
      onSubmit={(event) => {
        event.preventDefault()
        save()
      }}
    >
      {database && (
        <Segmented
          label="Rules"
          value={inherit ? 'org' : 'custom'}
          options={[
            { value: 'org', label: 'Organization default' },
            { value: 'custom', label: 'Custom' },
          ]}
          onChange={(v) => setInherit(v === 'org')}
        />
      )}

      <fieldset disabled={inherit} className="space-y-5 disabled:opacity-60">
        <div className="flex items-center justify-between gap-4">
          <div>
            <div className="text-sm font-medium">Required approvals</div>
            <div className="text-xs text-muted-foreground">
              Approvals from people other than the author. Zero lets anyone who can manage CAN Databases merge without
              review.
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-1">
            <Button
              type="button"
              variant="outline"
              size="icon-sm"
              aria-label="Fewer approvals"
              disabled={shown.required_approvals <= 0}
              onClick={() => setDraft((d) => ({ ...d, required_approvals: d.required_approvals - 1 }))}
            >
              <Minus />
            </Button>
            <span className="w-8 text-center font-mono text-sm tabular-nums">{shown.required_approvals}</span>
            <Button
              type="button"
              variant="outline"
              size="icon-sm"
              aria-label="More approvals"
              disabled={shown.required_approvals >= maxApprovals}
              onClick={() => setDraft((d) => ({ ...d, required_approvals: d.required_approvals + 1 }))}
            >
              <Plus />
            </Button>
          </div>
        </div>
        <Toggle
          checked={shown.dismiss_stale_approvals}
          onChange={(v) => setDraft((d) => ({ ...d, dismiss_stale_approvals: v }))}
          title="Dismiss stale approvals"
          description="Approvals stop counting when the proposal's file is updated, so reviewers approve the file that lands."
        />
        <Toggle
          checked={shown.require_up_to_date}
          onChange={(v) => setDraft((d) => ({ ...d, require_up_to_date: v }))}
          title="Require up to date"
          description="A proposal must be based on the latest version, so merging never silently undoes another change."
        />
      </fieldset>

      <FormError error={error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={pending}>
          {pending ? 'Saving…' : 'Save rules'}
        </Button>
      </DialogFooter>
    </form>
  )
}

function Toggle({
  checked,
  onChange,
  title,
  description,
}: {
  checked: boolean
  onChange: (checked: boolean) => void
  title: string
  description: string
}) {
  return (
    <label className="flex items-start gap-3">
      <Checkbox checked={checked} onCheckedChange={(v) => onChange(v === true)} className="mt-0.5" />
      <span>
        <span className="block text-sm font-medium">{title}</span>
        <span className="block text-xs text-muted-foreground">{description}</span>
      </span>
    </label>
  )
}
