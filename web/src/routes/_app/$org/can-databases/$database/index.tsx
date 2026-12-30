import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Download, GitPullRequestArrow } from 'lucide-react'
import { useState } from 'react'
import { CANDatabaseDialog } from '@/components/can/database-dialog'
import { ProposalStatus } from '@/components/can/proposal-status'
import { ReviewRulesDialog } from '@/components/can/review-rules-dialog'
import { ProposeDialog } from '@/components/can/upload-dialog'
import { VersionViewer, type VersionView } from '@/components/can/version-viewer'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { SettingRow } from '@/components/app/setting-row'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Segmented } from '@/components/ui/segmented'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useAccess, useOrg } from '@/hooks/use-org'
import { useVehicles } from '@/hooks/use-vehicle'
import {
  canDatabaseQuery,
  canProposalsQuery,
  canReviewRulesQuery,
  canVersionQuery,
  describeRules,
  downloadCANVersion,
  useDeleteCANDatabase,
  useDeleteCANVersion,
  type CANVersion,
} from '@/lib/can'
import { displayName, membersQuery } from '@/lib/core'
import { formatCount, formatRelative } from '@/lib/format'

type Search = { version?: string; message?: string; view?: VersionView }

export const Route = createFileRoute('/_app/$org/can-databases/$database/')({
  validateSearch: (search: Record<string, unknown>): Search => ({
    version: typeof search.version === 'string' ? search.version : undefined,
    message: typeof search.message === 'string' ? search.message : undefined,
    view: search.view === 'signals' ? 'signals' : undefined,
  }),
  component: CANDatabasePage,
})

function CANDatabasePage() {
  const org = useOrg()
  const access = useAccess(org.id)
  const vehicles = useVehicles()
  const navigate = useNavigate({ from: Route.fullPath })
  const { database: databaseID } = Route.useParams()
  const search = Route.useSearch()
  const database = useQuery(canDatabaseQuery(org.id, databaseID))
  const members = useQuery(membersQuery(org.id))
  const deleteVersion = useDeleteCANVersion(org.id)
  const deleteDatabase = useDeleteCANDatabase(org.id)
  const manage = access.can('can.manage')
  const bypass = access.can('can.bypass')
  const proposals = useQuery(canProposalsQuery(org.id, databaseID, 'all'))
  const orgRules = useQuery(canReviewRulesQuery(org.id))
  const [proposing, setProposing] = useState(false)
  const [editingRules, setEditingRules] = useState(false)
  const [showAllProposals, setShowAllProposals] = useState(false)
  const [editing, setEditing] = useState(false)
  const [removingVersion, setRemovingVersion] = useState<CANVersion | null>(null)
  const [removingDatabase, setRemovingDatabase] = useState(false)
  const [downloadError, setDownloadError] = useState<unknown>(null)

  const versions = database.data?.versions ?? []
  const selected = versions.find((v) => v.id === search.version) ?? versions[0]
  const version = useQuery({ ...canVersionQuery(org.id, databaseID, selected?.id ?? ''), enabled: !!selected })
  const usedBy = version.data?.vehicle_ids ?? []

  const vehicleName = (id: string) => vehicles.find((v) => v.id === id)
  const byline = (entityID: string | null) => {
    const member = members.data?.find((m) => m.entity_id === entityID)
    return member ? displayName(member) : null
  }
  const allProposals = proposals.data ?? []
  const openProposals = allProposals.filter((p) => p.status === 'open')
  const listedProposals = showAllProposals ? allProposals : openProposals
  const proposalNumber = (id: string | null) => allProposals.find((p) => p.id === id)?.number
  const openProposal = (number: number) =>
    void navigate({
      to: '/$org/can-databases/$database/proposals/$proposal',
      params: { org: org.slug, database: databaseID, proposal: String(number) },
    })
  const select = (next: Search) =>
    void navigate({ search: (prev) => ({ ...prev, ...next }), replace: true, resetScroll: false })

  const download = async () => {
    if (!selected) return
    setDownloadError(null)
    try {
      await downloadCANVersion(org.id, databaseID, selected.id)
    } catch (error) {
      setDownloadError(error)
    }
  }

  if (!database.data) {
    return (
      <>
        <PageHeader title="CAN Database" scope="org" parent={<Parent org={org.slug} />} />
        <div className="p-4 md:p-6">
          <FormError error={database.error} />
        </div>
      </>
    )
  }
  const d = database.data
  const definition = version.data?.definition

  return (
    <>
      <PageHeader title={d.name} scope="org" parent={<Parent org={org.slug} />}>
        {selected && (
          <Button variant="outline" size="sm" onClick={() => void download()}>
            <Download />
            Download v{selected.number}
          </Button>
        )}
        {manage && (
          <Button size="sm" onClick={() => setProposing(true)}>
            <GitPullRequestArrow />
            Propose version
          </Button>
        )}
      </PageHeader>

      <div className="space-y-6 p-4 md:p-6">
        <section className="space-y-2">
          <h1 className="font-display text-4xl leading-none font-bold">{d.name}</h1>
          <p className="max-w-2xl text-sm text-muted-foreground">{d.description || 'No description'}</p>
        </section>

        <FormError error={downloadError} />

        <StatGrid className="grid-cols-2 md:grid-cols-3 xl:grid-cols-6">
          <Stat
            label="Version"
            value={selected ? `v${selected.number}` : '—'}
            hint={selected ? `of ${d.version_count}` : 'none uploaded'}
            size="lg"
          />
          <Stat label="Messages" value={selected ? formatCount(selected.message_count) : '—'} size="lg" />
          <Stat label="Signals" value={selected ? formatCount(selected.signal_count) : '—'} size="lg" />
          <Stat label="Nodes" value={selected ? formatCount(selected.node_count) : '—'} size="lg" />
          <Stat
            label="Warnings"
            value={selected ? formatCount(selected.warning_count) : '—'}
            hint={selected && (selected.warning_count ? 'see below' : 'none')}
            size="lg"
          />
          <Stat
            label="Vehicles"
            value={formatCount(usedBy.length)}
            hint={selected ? `use v${selected.number}` : undefined}
            size="lg"
          />
        </StatGrid>

        <div className="grid items-start gap-4 xl:grid-cols-12">
          <div className="space-y-4 xl:col-span-8">
            {(allProposals.length > 0 || manage) && (
              <Panel
                title="Proposals"
                meta={showAllProposals ? undefined : `${openProposals.length} open`}
                actions={
                  allProposals.length > openProposals.length && (
                    <Segmented
                      label="Proposals shown"
                      value={showAllProposals ? 'all' : 'open'}
                      options={[
                        { value: 'open', label: 'Open' },
                        { value: 'all', label: 'All' },
                      ]}
                      onChange={(v) => setShowAllProposals(v === 'all')}
                      className="h-7 text-xs"
                    />
                  )
                }
                bodyClassName="max-h-96 overflow-y-auto px-0 pb-0"
              >
                {listedProposals.length === 0 ? (
                  <div className="flex flex-col items-start gap-3 px-4 pb-4">
                    <p className="text-sm text-muted-foreground">
                      {versions.length === 0
                        ? 'Propose a DBC file to create the first version.'
                        : 'No open proposals. Propose a new file to change this database.'}
                    </p>
                    {manage && (
                      <Button size="sm" variant="outline" onClick={() => setProposing(true)}>
                        <GitPullRequestArrow />
                        Propose version
                      </Button>
                    )}
                  </div>
                ) : (
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead className="w-14">#</TableHead>
                        <TableHead>Proposal</TableHead>
                        <TableHead>Status</TableHead>
                        <TableHead>Updated</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {listedProposals.map((p) => {
                        const who = byline(p.created_by)
                        return (
                          <TableRow key={p.id} className="relative cursor-pointer">
                            <TableCell className="align-top font-mono text-xs text-muted-foreground">
                              #{p.number}
                            </TableCell>
                            <TableCell className="max-w-96 whitespace-normal">
                              <button
                                type="button"
                                onClick={() => openProposal(p.number)}
                                className="text-left font-medium outline-none after:absolute after:inset-0 focus-visible:underline"
                              >
                                {p.title}
                              </button>
                              <div className="text-xs text-muted-foreground">
                                {who ? `${who} · ` : ''}
                                {p.revision_count === 1 ? '1 revision' : `${p.revision_count} revisions`}
                              </div>
                            </TableCell>
                            <TableCell className="align-top">
                              <ProposalStatus
                                proposal={p}
                                mergedAs={versions.find((v) => v.id === p.version_id)?.number}
                              />
                            </TableCell>
                            <TableCell className="align-top text-muted-foreground">
                              {formatRelative(p.updated_at)}
                            </TableCell>
                          </TableRow>
                        )
                      })}
                    </TableBody>
                  </Table>
                )}
              </Panel>
            )}
            <Panel title="Versions" meta={`${versions.length}`} bodyClassName="max-h-96 overflow-y-auto px-0 pb-0">
              {versions.length === 0 ? (
                <p className="px-4 pb-4 text-sm text-muted-foreground">
                  Versions appear here once a proposal is merged.
                </p>
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Version</TableHead>
                      <TableHead>File</TableHead>
                      <TableHead className="text-right">Signals</TableHead>
                      <TableHead>Uploaded</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {versions.map((v) => {
                      const who = byline(v.created_by)
                      return (
                        <TableRow
                          key={v.id}
                          data-state={v.id === selected?.id ? 'selected' : undefined}
                          className="relative cursor-pointer"
                        >
                          <TableCell className="align-top">
                            <button
                              type="button"
                              onClick={() => select({ version: v.id, message: undefined })}
                              className="font-mono text-xs font-medium outline-none after:absolute after:inset-0 focus-visible:underline"
                            >
                              v{v.number}
                            </button>
                            {v.id === versions[0].id && (
                              <Badge variant="outline" className="ml-2">
                                Latest
                              </Badge>
                            )}
                          </TableCell>
                          <TableCell className="max-w-80 whitespace-normal">
                            <div className="truncate font-mono text-xs">{v.filename}</div>
                            {(v.note || v.proposal_id) && (
                              <div className="text-xs text-muted-foreground">
                                {proposalNumber(v.proposal_id) !== undefined && (
                                  <Link
                                    to="/$org/can-databases/$database/proposals/$proposal"
                                    params={{
                                      org: org.slug,
                                      database: databaseID,
                                      proposal: String(proposalNumber(v.proposal_id)),
                                    }}
                                    className="relative z-10 mr-1 font-mono text-hud hover:underline"
                                  >
                                    #{proposalNumber(v.proposal_id)}
                                  </Link>
                                )}
                                {v.note}
                              </div>
                            )}
                          </TableCell>
                          <TableCell className="text-right font-mono text-xs tabular-nums">
                            {formatCount(v.signal_count)}
                          </TableCell>
                          <TableCell className="text-muted-foreground">
                            {formatRelative(v.created_at)}
                            {who && <div className="text-xs">by {who}</div>}
                          </TableCell>
                        </TableRow>
                      )
                    })}
                  </TableBody>
                </Table>
              )}
            </Panel>
          </div>

          <Panel title="Manage" className="xl:col-span-4" bodyClassName="px-0 pb-0">
            <div className="divide-y border-t">
              <SettingRow
                title="Review rules"
                description={`${describeRules(d.review_rules)}${d.review_rules.source === 'database' ? ', set for this database.' : ', from the organization.'}`}
              >
                {bypass && (
                  <Button variant="outline" size="sm" onClick={() => setEditingRules(true)}>
                    Edit
                  </Button>
                )}
              </SettingRow>
              {manage && (
                <SettingRow title="Edit details" description="Change its name and description.">
                  <Button variant="outline" size="sm" onClick={() => setEditing(true)}>
                    Edit
                  </Button>
                </SettingRow>
              )}
              {manage && selected && (
                <SettingRow
                  title={`Delete v${selected.number}`}
                  description={usedBy.length ? 'Vehicles still use this version.' : 'Remove this version’s file.'}
                >
                  <Button
                    variant="destructive"
                    size="sm"
                    disabled={usedBy.length > 0}
                    onClick={() => setRemovingVersion(selected)}
                  >
                    Delete
                  </Button>
                </SettingRow>
              )}
              {manage && (
                <SettingRow
                  title="Delete database"
                  description={
                    d.vehicle_ids.length ? 'Vehicles still use one of its versions.' : 'Remove it and every version.'
                  }
                >
                  <Button
                    variant="destructive"
                    size="sm"
                    disabled={d.vehicle_ids.length > 0}
                    onClick={() => setRemovingDatabase(true)}
                  >
                    Delete
                  </Button>
                </SettingRow>
              )}
            </div>
          </Panel>
        </div>

        {selected && (
          <section className="space-y-4">
            <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
              <h2 className="text-lg font-semibold">Version {selected.number}</h2>
              <span className="font-mono text-xs text-muted-foreground">{selected.filename}</span>
              {usedBy.length > 0 && (
                <span className="flex flex-wrap items-center gap-1 text-sm text-muted-foreground">
                  used by
                  {usedBy.map((id) => {
                    const v = vehicleName(id)
                    return v ? (
                      <Link key={id} to="/$org/vehicles/$vehicle" params={{ org: org.slug, vehicle: v.slug }}>
                        <Badge variant="outline" className="hover:text-foreground">
                          {v.name}
                        </Badge>
                      </Link>
                    ) : null
                  })}
                </span>
              )}
            </div>
            <FormError error={version.error} />
            {definition && (
              <VersionViewer
                key={selected.id}
                definition={definition}
                view={search.view ?? 'messages'}
                message={search.message}
                onSelectView={(view) => select({ view: view === 'messages' ? undefined : view })}
                onSelectMessage={(message) => select({ message, view: undefined })}
              />
            )}
          </section>
        )}
      </div>

      <ProposeDialog
        orgID={org.id}
        database={d}
        open={proposing}
        onOpenChange={setProposing}
        onProposed={(p) => openProposal(p.number)}
      />
      <ReviewRulesDialog
        orgID={org.id}
        database={d}
        rules={d.review_rules}
        orgRules={orgRules.data}
        open={editingRules}
        onOpenChange={setEditingRules}
      />
      <CANDatabaseDialog orgID={org.id} database={d} open={editing} onOpenChange={setEditing} />
      <ConfirmDialog
        open={removingVersion !== null}
        onOpenChange={(open) => !open && setRemovingVersion(null)}
        title={`Delete version ${removingVersion?.number}?`}
        description="Its DBC file is removed for good. Other versions are kept, and the numbers of later versions don't change."
        action="Delete version"
        onConfirm={() =>
          deleteVersion
            .mutateAsync({ databaseID, id: removingVersion!.id })
            .then(() => select({ version: undefined, message: undefined }))
        }
      />
      <ConfirmDialog
        open={removingDatabase}
        onOpenChange={setRemovingDatabase}
        title={`Delete ${d.name}?`}
        description={`This removes ${d.version_count === 1 ? 'its only version' : `all ${d.version_count} of its versions`} for good.`}
        action="Delete database"
        confirmText={d.name}
        onConfirm={() =>
          deleteDatabase
            .mutateAsync(d.id)
            .then(() => navigate({ to: '/$org/can-databases', params: { org: org.slug } }))
        }
      />
    </>
  )
}

function Parent({ org }: { org: string }) {
  return (
    <Link to="/$org/can-databases" params={{ org }} className="truncate text-muted-foreground hover:text-foreground">
      CAN Databases
    </Link>
  )
}
