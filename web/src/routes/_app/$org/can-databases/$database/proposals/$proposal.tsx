import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import {
  ChevronDown,
  CircleCheck,
  CircleX,
  FileUp,
  GitMerge,
  MessageSquare,
  MessageSquareWarning,
  Pencil,
  ShieldAlert,
  TriangleAlert,
  type LucideIcon,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { DiffViewer } from '@/components/can/diff-viewer'
import { FileDiff } from '@/components/can/file-diff'
import { ProposalEditDialog } from '@/components/can/proposal-edit-dialog'
import { ProposalStatus } from '@/components/can/proposal-status'
import { UpdateFileDialog } from '@/components/can/upload-dialog'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { Panel } from '@/components/hud/panel'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Button } from '@/components/ui/button'
import { Segmented } from '@/components/ui/segmented'
import { Textarea } from '@/components/ui/textarea'
import { useAccess, useOrg } from '@/hooks/use-org'
import {
  canProposalQuery,
  canRevisionFileQuery,
  canRevisionQuery,
  canVersionFileQuery,
  canVersionQuery,
  dbcBlockers,
  describeRules,
  useMergeCANProposal,
  useReviewCANProposal,
  useSetCANProposalOpen,
  type CANProposalDetail,
  type CANReview,
  type CANReviewState,
  type CANRevision,
} from '@/lib/can'
import { displayName, meQuery, membersQuery } from '@/lib/core'
import { diffDBC } from '@/lib/dbc-diff'
import { formatRelative } from '@/lib/format'
import { cn } from '@/lib/utils'

type Tab = 'changes' | 'file'
type Search = { tab?: Tab; revision?: string }

export const Route = createFileRoute('/_app/$org/can-databases/$database/proposals/$proposal')({
  validateSearch: (search: Record<string, unknown>): Search => ({
    tab: search.tab === 'file' ? search.tab : undefined,
    revision: typeof search.revision === 'string' ? search.revision : undefined,
  }),
  component: ProposalPage,
})

function ProposalPage() {
  const org = useOrg()
  const access = useAccess(org.id)
  const navigate = useNavigate({ from: Route.fullPath })
  const { database: databaseID, proposal: param } = Route.useParams()
  const number = Number(param)
  const search = Route.useSearch()
  const proposal = useQuery(canProposalQuery(org.id, databaseID, number))
  const members = useQuery(membersQuery(org.id))
  const me = useQuery(meQuery)
  const [editing, setEditing] = useState(false)
  const [updating, setUpdating] = useState(false)

  const nameOf = (entityID: string | null) => {
    const member = members.data?.find((m) => m.entity_id === entityID)
    return member ? displayName(member) : 'Someone'
  }
  const select = (next: Search) => void navigate({ search: (prev) => ({ ...prev, ...next }), replace: true })

  const p = proposal.data
  if (!p) {
    return (
      <>
        <PageHeader title={`#${param}`} scope="org" parent={<Parents org={org.slug} databaseID={databaseID} />} />
        <div className="p-4 md:p-6">
          <FormError error={proposal.error} />
        </div>
      </>
    )
  }

  const mine = p.created_by !== null && p.created_by === me.data?.entity_id
  const editor = access.can('can.manage') || mine
  const tab = search.tab ?? 'changes'
  const revision = p.revisions.find((r) => r.id === search.revision) ?? p.current_revision
  const next = (p.latest_version?.number ?? 0) + 1

  return (
    <>
      <PageHeader
        title={`#${p.number}`}
        scope="org"
        parent={<Parents org={org.slug} databaseID={databaseID} name={p.database.name} />}
      >
        {editor && p.status === 'open' && (
          <>
            <Button variant="outline" size="sm" onClick={() => setEditing(true)}>
              <Pencil />
              Edit
            </Button>
            <Button size="sm" onClick={() => setUpdating(true)}>
              <FileUp />
              Update file
            </Button>
          </>
        )}
      </PageHeader>

      <div className="space-y-6 p-4 md:p-6">
        <section className="space-y-2">
          <h1 className="text-2xl font-semibold">
            {p.title} <span className="font-normal text-muted-foreground">#{p.number}</span>
          </h1>
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
            <ProposalStatus proposal={p} className="text-sm text-foreground" />
            <span>
              {nameOf(p.created_by)} {p.status === 'open' ? `proposes v${next}` : 'proposed a new version'}
            </span>
            <span>·</span>
            <span>{p.current_revision.base_version_id ? `based on v${p.base_version?.number}` : 'first version'}</span>
            <span>·</span>
            <span>opened {formatRelative(p.created_at)}</span>
          </div>
        </section>

        <div className="grid items-start gap-4 xl:grid-cols-12">
          <div className="min-w-0 space-y-4 xl:col-span-8">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <Segmented
                label="View"
                value={tab}
                options={[
                  { value: 'changes', label: 'Changes' },
                  { value: 'file', label: 'File' },
                ]}
                onChange={(v) => select({ tab: v === 'changes' ? undefined : v })}
                className="h-8"
              />
              <Comparing proposal={p} revision={revision} />
            </div>
            {tab === 'changes' && <Changes orgID={org.id} proposal={p} revision={revision} />}
            {tab === 'file' && <File orgID={org.id} proposal={p} revision={revision} />}
          </div>

          <div className="space-y-4 xl:col-span-4">
            <MergePanel
              orgID={org.id}
              orgSlug={org.slug}
              proposal={p}
              nameOf={nameOf}
              canMerge={access.can('can.manage') || access.can('can.bypass')}
              canBypass={access.can('can.bypass')}
              editor={editor}
              onUpdateFile={() => setUpdating(true)}
            />
            <Conversation orgID={org.id} proposal={p} nameOf={nameOf} canReview={access.can('can.review') && !mine} />
            <Reviewers proposal={p} nameOf={nameOf} />
            <Revisions
              proposal={p}
              selected={revision.id}
              nameOf={nameOf}
              onSelect={(id) => select({ revision: id === p.current_revision.id ? undefined : id })}
            />
          </div>
        </div>
      </div>

      <ProposalEditDialog orgID={org.id} proposal={p} open={editing} onOpenChange={setEditing} />
      <UpdateFileDialog orgID={org.id} proposal={p} open={updating} onOpenChange={setUpdating} />
    </>
  )
}

function Comparing({ proposal: p, revision }: { proposal: CANProposalDetail; revision: CANRevision }) {
  const base = revision.base_version_id
  const baseNumber =
    base === p.base_version?.id
      ? p.base_version?.number
      : base === p.latest_version?.id
        ? p.latest_version?.number
        : null
  return (
    <p className="font-mono text-xs text-muted-foreground">
      {base ? `v${baseNumber ?? '?'}` : 'empty'} → revision {revision.number}
      {revision.id !== p.current_revision.id && <span className="ml-1 text-status-warning">(not current)</span>}
    </p>
  )
}

function Changes({
  orgID,
  proposal: p,
  revision,
}: {
  orgID: string
  proposal: CANProposalDetail
  revision: CANRevision
}) {
  const after = useQuery(canRevisionQuery(orgID, p.database_id, p.number, revision.id))
  const before = useQuery({
    ...canVersionQuery(orgID, p.database_id, revision.base_version_id ?? ''),
    enabled: !!revision.base_version_id,
  })
  const ready = after.data && (!revision.base_version_id || before.data)
  const diff = useMemo(
    () => (ready ? diffDBC(before.data?.definition ?? null, after.data!.definition) : null),
    [ready, before.data, after.data],
  )
  if (after.error || before.error) return <FormError error={after.error ?? before.error} />
  if (!diff) return <p className="text-sm text-muted-foreground">Comparing…</p>
  return <DiffViewer key={revision.id} diff={diff} />
}

function File({ orgID, proposal: p, revision }: { orgID: string; proposal: CANProposalDetail; revision: CANRevision }) {
  const after = useQuery(canRevisionFileQuery(orgID, p.database_id, p.number, revision.id))
  const before = useQuery({
    ...canVersionFileQuery(orgID, p.database_id, revision.base_version_id ?? ''),
    enabled: !!revision.base_version_id,
  })
  if (after.error || before.error) return <FormError error={after.error ?? before.error} />
  if (after.data === undefined || (revision.base_version_id && before.data === undefined)) {
    return <p className="text-sm text-muted-foreground">Loading files…</p>
  }
  const baseName = revision.base_version_id
    ? `v${baseNumber(p, revision)} · ${p.base_version?.filename ?? ''}`
    : 'empty'
  return (
    <FileDiff
      before={before.data ?? ''}
      after={after.data}
      beforeName={baseName}
      afterName={`revision ${revision.number} · ${revision.filename}`}
    />
  )
}

function baseNumber(p: CANProposalDetail, r: CANRevision) {
  if (r.base_version_id === p.base_version?.id) return p.base_version?.number
  if (r.base_version_id === p.latest_version?.id) return p.latest_version?.number
  return '?'
}

type Event =
  | { kind: 'opened'; at: string; who: string | null }
  | { kind: 'revision'; at: string; who: string | null; revision: CANRevision }
  | { kind: 'review'; at: string; who: string | null; review: CANReview; revision: number }
  | { kind: 'merged' | 'closed'; at: string; who: string | null }

const reviewMeta: Record<CANReviewState, { icon: LucideIcon; verb: string; tone: string }> = {
  approved: { icon: CircleCheck, verb: 'approved', tone: 'text-status-good' },
  changes_requested: { icon: MessageSquareWarning, verb: 'requested changes', tone: 'text-status-serious' },
  commented: { icon: MessageSquare, verb: 'commented', tone: 'text-muted-foreground' },
}

function Conversation({
  orgID,
  proposal: p,
  nameOf,
  canReview,
}: {
  orgID: string
  proposal: CANProposalDetail
  nameOf: (id: string | null) => string
  canReview: boolean
}) {
  const revisionNumber = new Map(p.revisions.map((r) => [r.id, r.number]))
  const events: Event[] = [
    { kind: 'opened', at: p.created_at, who: p.created_by },
    ...p.revisions
      .filter((r) => r.number > 1)
      .map((r): Event => ({ kind: 'revision', at: r.created_at, who: r.created_by, revision: r })),
    ...p.reviews.map((r): Event => ({
      kind: 'review',
      at: r.created_at,
      who: r.reviewer_id,
      review: r,
      revision: revisionNumber.get(r.revision_id) ?? 0,
    })),
  ]
  if (p.merged_at) events.push({ kind: 'merged', at: p.merged_at, who: p.merged_by })
  if (p.closed_at) events.push({ kind: 'closed', at: p.closed_at, who: p.closed_by })
  events.sort((a, b) => a.at.localeCompare(b.at))

  return (
    <Panel title="Conversation" meta={p.reviews.length ? `${p.reviews.length}` : undefined}>
      <div className="space-y-4">
        <p className={cn('text-sm whitespace-pre-line', !p.description && 'text-muted-foreground')}>
          {p.description || 'No description.'}
        </p>
        <ol className="relative ml-1.5 space-y-3 border-l pl-5">
          {events.map((e, i) => (
            <li key={i} className="relative">
              <TimelineEvent event={e} nameOf={nameOf} />
            </li>
          ))}
        </ol>
        {p.status === 'open' && <ReviewForm orgID={orgID} proposal={p} canDecide={canReview} />}
      </div>
    </Panel>
  )
}

function TimelineEvent({ event: e, nameOf }: { event: Event; nameOf: (id: string | null) => string }) {
  const when = <span className="text-muted-foreground">{formatRelative(e.at)}</span>
  const dot = 'absolute top-1 -left-[1.6rem] size-3.5 rounded-full bg-background'
  switch (e.kind) {
    case 'opened':
      return (
        <p className="text-sm">
          <GitMerge className={cn(dot, 'text-muted-foreground')} />
          <span className="font-medium">{nameOf(e.who)}</span> opened this proposal {when}
        </p>
      )
    case 'revision':
      return (
        <p className="text-sm">
          <FileUp className={cn(dot, 'text-muted-foreground')} />
          <span className="font-medium">{nameOf(e.who)}</span> uploaded revision {e.revision.number}{' '}
          <span className="font-mono text-xs text-muted-foreground">{e.revision.filename}</span> {when}
        </p>
      )
    case 'review': {
      const meta = reviewMeta[e.review.state]
      const Icon = meta.icon
      return (
        <div className="space-y-2">
          <p className="text-sm">
            <Icon className={cn(dot, meta.tone)} />
            <span className="font-medium">{nameOf(e.who)}</span> {meta.verb}
            {e.review.state !== 'commented' && (
              <span className="text-muted-foreground"> on revision {e.revision} ·</span>
            )}{' '}
            {when}
          </p>
          {e.review.body && (
            <div className="rounded-lg border bg-panel-raised px-3 py-2 text-sm whitespace-pre-line">
              {e.review.body}
            </div>
          )}
        </div>
      )
    }
    case 'merged':
      return (
        <p className="text-sm">
          <GitMerge className={cn(dot, 'text-hud')} />
          <span className="font-medium">{nameOf(e.who)}</span> merged this proposal {when}
        </p>
      )
    case 'closed':
      return (
        <p className="text-sm">
          <CircleX className={cn(dot, 'text-muted-foreground')} />
          <span className="font-medium">{nameOf(e.who)}</span> closed this proposal {when}
        </p>
      )
  }
}

function ReviewForm({
  orgID,
  proposal: p,
  canDecide,
}: {
  orgID: string
  proposal: CANProposalDetail
  canDecide: boolean
}) {
  const review = useReviewCANProposal(orgID)
  const [body, setBody] = useState('')
  const submit = (state: CANReviewState) =>
    review.mutate({ databaseID: p.database_id, number: p.number, state, body }, { onSuccess: () => setBody('') })
  return (
    <form
      id="review"
      className="space-y-3 border-t pt-4"
      onSubmit={(event) => {
        event.preventDefault()
        submit('commented')
      }}
    >
      <Textarea
        value={body}
        onChange={(e) => setBody(e.target.value)}
        placeholder={canDecide ? 'Leave a comment, or explain your review' : 'Leave a comment'}
        maxLength={5000}
        rows={3}
      />
      <FormError error={review.error} />
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="submit" variant="outline" size="sm" disabled={review.isPending || !body.trim()}>
          Comment
        </Button>
        {canDecide && (
          <>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={review.isPending}
              onClick={() => submit('changes_requested')}
            >
              <MessageSquareWarning />
              Request changes
            </Button>
            <Button type="button" size="sm" disabled={review.isPending} onClick={() => submit('approved')}>
              <CircleCheck />
              Approve
            </Button>
          </>
        )}
      </div>
    </form>
  )
}

function MergePanel({
  orgID,
  orgSlug,
  proposal: p,
  nameOf,
  canMerge,
  canBypass,
  editor,
  onUpdateFile,
}: {
  orgID: string
  orgSlug: string
  proposal: CANProposalDetail
  nameOf: (id: string | null) => string
  canMerge: boolean
  canBypass: boolean
  editor: boolean
  onUpdateFile: () => void
}) {
  const merge = useMergeCANProposal(orgID)
  const setOpen = useSetCANProposalOpen(orgID)
  const [confirmMerge, setConfirmMerge] = useState(false)
  const [confirmBypass, setConfirmBypass] = useState(false)
  const [confirmClose, setConfirmClose] = useState(false)
  const c = p.checks
  const next = (p.latest_version?.number ?? 0) + 1
  const blockers = dbcBlockers(merge.error)
  const bypassable = canBypass && !c.mergeable
  const doMerge = (bypass: boolean) => merge.mutateAsync({ databaseID: p.database_id, number: p.number, bypass })

  if (p.status === 'merged') {
    return (
      <Panel title="Merged">
        <div className="space-y-3 text-sm">
          <p className="flex items-center gap-2">
            <GitMerge className="size-4 text-hud" />
            {nameOf(p.merged_by)} merged this {p.merged_at && formatRelative(p.merged_at)}.
          </p>
          {p.version_id && (
            <Link
              to="/$org/can-databases/$database"
              params={{ org: orgSlug, database: p.database_id }}
              search={{ version: p.version_id }}
              className="text-hud hover:underline"
            >
              View the version
            </Link>
          )}
        </div>
      </Panel>
    )
  }

  if (p.status === 'closed') {
    return (
      <Panel title="Closed">
        <div className="space-y-3 text-sm">
          <p className="text-muted-foreground">
            {nameOf(p.closed_by)} closed this {p.closed_at && formatRelative(p.closed_at)} without merging it.
          </p>
          {editor && (
            <Button
              variant="outline"
              size="sm"
              disabled={setOpen.isPending}
              onClick={() => setOpen.mutate({ databaseID: p.database_id, number: p.number, open: true })}
            >
              Reopen
            </Button>
          )}
          <FormError error={setOpen.error} />
        </div>
      </Panel>
    )
  }

  const approvalsOK = c.approved_by.length >= c.required_approvals
  const latest = p.latest_version
  const based = p.base_version

  return (
    <Panel title="Merge" meta={`${describeRules(p.review_rules)}`}>
      <div className="space-y-4">
        <ul className="space-y-2.5 text-sm">
          <Check
            ok={approvalsOK}
            label={
              c.required_approvals === 0
                ? 'No review required'
                : `${c.approved_by.length} of ${c.required_approvals} required ${c.required_approvals === 1 ? 'approval' : 'approvals'}`
            }
          />
          <Check
            ok={c.changes_requested_by.length === 0}
            label={
              c.changes_requested_by.length === 0
                ? 'No changes requested'
                : `Changes requested by ${c.changes_requested_by.map(nameOf).join(', ')}`
            }
          />
          {c.outdated ? (
            <Check
              ok={false}
              warn={!p.review_rules.require_up_to_date}
              label={`Based on ${based ? `v${based.number}` : 'no version'}; v${latest?.number} is the latest`}
              hint={
                p.review_rules.require_up_to_date
                  ? `Update the file so it builds on v${latest?.number}.`
                  : `Merging replaces v${latest?.number}, including changes this file doesn't have.`
              }
            />
          ) : (
            <Check
              ok
              label={latest ? `Based on v${latest.number}, the latest version` : 'This will be the first version'}
            />
          )}
        </ul>

        <FormError error={merge.error} />
        {blockers.length > 0 && (
          <ul className="list-disc pl-5 text-xs text-muted-foreground">
            {blockers.map((b) => (
              <li key={b}>{b}</li>
            ))}
          </ul>
        )}

        <div className="flex flex-wrap gap-2">
          {canMerge && (
            <div className="flex">
              <Button
                size="sm"
                disabled={!c.mergeable || merge.isPending}
                onClick={() => setConfirmMerge(true)}
                className={cn(bypassable && 'rounded-r-none')}
              >
                <GitMerge />
                Merge as v{next}
              </Button>
              {bypassable && (
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      size="sm"
                      aria-label="More merge options"
                      disabled={merge.isPending}
                      className="rounded-l-none border-l border-background/30 px-2"
                    >
                      <ChevronDown />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="start" className="w-72">
                    <DropdownMenuItem onSelect={() => setConfirmBypass(true)} className="items-start">
                      <ShieldAlert className="mt-0.5" />
                      <span>
                        <span className="block">Merge without review</span>
                        <span className="block text-xs text-muted-foreground">
                          Skip the review rules for this proposal.
                        </span>
                      </span>
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              )}
            </div>
          )}
          {editor && c.outdated && (
            <Button size="sm" variant="outline" onClick={onUpdateFile}>
              <FileUp />
              Update file
            </Button>
          )}
          {editor && (
            <Button size="sm" variant="destructive" onClick={() => setConfirmClose(true)}>
              <CircleX />
              Close
            </Button>
          )}
        </div>
        {!canMerge && (
          <p className="text-xs text-muted-foreground">Someone who can manage CAN Databases merges proposals.</p>
        )}
      </div>

      <ConfirmDialog
        open={confirmMerge}
        onOpenChange={setConfirmMerge}
        title={`Merge #${p.number} as v${next}?`}
        description={`Revision ${p.current_revision.number} becomes v${next}, the latest version of ${p.database.name}.`}
        action={`Merge as v${next}`}
        variant="default"
        onConfirm={() => doMerge(false)}
      />
      <ConfirmDialog
        open={confirmBypass}
        onOpenChange={setConfirmBypass}
        title={`Merge #${p.number} without meeting its rules?`}
        description={
          <>
            It becomes v{next} even though {c.blockers.join(', and ')}. Only people who can bypass review rules can do
            this.
          </>
        }
        action={`Merge as v${next}`}
        onConfirm={() => doMerge(true)}
      />
      <ConfirmDialog
        open={confirmClose}
        onOpenChange={setConfirmClose}
        title={`Close #${p.number}?`}
        description="It stops accepting reviews and can't be merged until it's reopened. Its files and reviews are kept."
        action="Close proposal"
        onConfirm={() => setOpen.mutateAsync({ databaseID: p.database_id, number: p.number, open: false })}
      />
    </Panel>
  )
}

function Check({ ok, warn, label, hint }: { ok: boolean; warn?: boolean; label: string; hint?: string }) {
  const Icon = ok ? CircleCheck : warn ? TriangleAlert : CircleX
  return (
    <li className="flex items-start gap-2">
      <Icon
        className={cn(
          'mt-0.5 size-4 shrink-0',
          ok ? 'text-status-good' : warn ? 'text-status-warning' : 'text-status-critical',
        )}
      />
      <span>
        {label}
        {hint && <span className="block text-xs text-muted-foreground">{hint}</span>}
      </span>
    </li>
  )
}

function Reviewers({ proposal: p, nameOf }: { proposal: CANProposalDetail; nameOf: (id: string | null) => string }) {
  const latest = new Map<string, CANReview>()
  for (const r of p.reviews) if (r.state !== 'commented') latest.set(r.reviewer_id, r)
  const rows = [...latest.values()]
  return (
    <Panel title="Reviewers" meta={rows.length ? `${rows.length}` : undefined}>
      {rows.length === 0 ? (
        <p className="text-sm text-muted-foreground">Nobody has approved or requested changes yet.</p>
      ) : (
        <ul className="space-y-2 text-sm">
          {rows.map((r) => {
            const stale = r.state === 'approved' && !p.checks.approved_by.includes(r.reviewer_id)
            const meta = reviewMeta[r.state]
            const Icon = stale ? CircleCheck : meta.icon
            return (
              <li key={r.reviewer_id} className="flex items-center gap-2">
                <Icon className={cn('size-4 shrink-0', stale ? 'text-subtle-foreground' : meta.tone)} />
                <span className="min-w-0 flex-1 truncate">{nameOf(r.reviewer_id)}</span>
                <span className="text-xs text-muted-foreground">
                  {stale ? 'Approved an older file' : r.state === 'approved' ? 'Approved' : 'Requested changes'}
                </span>
              </li>
            )
          })}
        </ul>
      )}
    </Panel>
  )
}

function Revisions({
  proposal: p,
  selected,
  nameOf,
  onSelect,
}: {
  proposal: CANProposalDetail
  selected: string
  nameOf: (id: string | null) => string
  onSelect: (id: string) => void
}) {
  return (
    <Panel title="Revisions" meta={`${p.revisions.length}`} bodyClassName="px-0 pb-0">
      <ul className="divide-y border-t">
        {p.revisions.map((r) => (
          <li key={r.id}>
            <button
              type="button"
              onClick={() => onSelect(r.id)}
              className={cn(
                'flex w-full items-start gap-3 px-4 py-2.5 text-left outline-none hover:bg-muted/40 focus-visible:bg-muted/40',
                r.id === selected && 'bg-muted/60',
              )}
            >
              <span className="font-mono text-xs text-muted-foreground">r{r.number}</span>
              <span className="min-w-0 flex-1">
                <span className="block truncate font-mono text-xs">{r.filename}</span>
                <span className="block text-xs text-muted-foreground">
                  {nameOf(r.created_by)} · {formatRelative(r.created_at)}
                </span>
              </span>
              {r.id === p.current_revision.id && <Badge variant="outline">Current</Badge>}
            </button>
          </li>
        ))}
      </ul>
    </Panel>
  )
}

function Parents({ org, databaseID, name }: { org: string; databaseID: string; name?: string }) {
  return (
    <>
      <Link to="/$org/can-databases" params={{ org }} className="truncate text-muted-foreground hover:text-foreground">
        CAN Databases
      </Link>
      <span className="text-subtle-foreground">/</span>
      <Link
        to="/$org/can-databases/$database"
        params={{ org, database: databaseID }}
        className="truncate text-muted-foreground hover:text-foreground"
      >
        {name ?? 'Database'}
      </Link>
    </>
  )
}
