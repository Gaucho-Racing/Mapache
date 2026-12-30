import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Download, Upload } from 'lucide-react'
import { useState } from 'react'
import { CANDatabaseDialog } from '@/components/can/database-dialog'
import { UploadDBCDialog } from '@/components/can/upload-dialog'
import { VersionViewer } from '@/components/can/version-viewer'
import { FormError } from '@/components/app/form'
import { PageHeader } from '@/components/app/page-header'
import { SettingRow } from '@/components/app/setting-row'
import { Panel } from '@/components/hud/panel'
import { Stat, StatGrid } from '@/components/hud/stat'
import { ConfirmDialog } from '@/components/settings/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useAccess, useOrg } from '@/hooks/use-org'
import { useVehicles } from '@/hooks/use-vehicle'
import {
  canDatabaseQuery,
  canVersionQuery,
  downloadCANVersion,
  useDeleteCANDatabase,
  useDeleteCANVersion,
  type CANVersion,
} from '@/lib/can'
import { displayName, membersQuery } from '@/lib/core'
import { formatCount, formatRelative } from '@/lib/format'

type Search = { version?: string; message?: string }

export const Route = createFileRoute('/_app/$org/can-databases/$database')({
  validateSearch: (search: Record<string, unknown>): Search => ({
    version: typeof search.version === 'string' ? search.version : undefined,
    message: typeof search.message === 'string' ? search.message : undefined,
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
  const [uploading, setUploading] = useState(false)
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
  const select = (next: Search) => void navigate({ search: (prev) => ({ ...prev, ...next }), replace: true })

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
          <Button size="sm" onClick={() => setUploading(true)}>
            <Upload />
            Upload version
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
          <Panel
            title="Versions"
            meta={`${versions.length}`}
            className={manage ? 'xl:col-span-8' : 'xl:col-span-12'}
            bodyClassName="max-h-96 overflow-y-auto px-0 pb-0"
          >
            {versions.length === 0 ? (
              <div className="flex flex-col items-start gap-3 px-4 pb-4">
                <p className="text-sm text-muted-foreground">
                  {manage ? 'Upload a DBC file to create the first version.' : 'No versions have been uploaded yet.'}
                </p>
                {manage && (
                  <Button size="sm" onClick={() => setUploading(true)}>
                    <Upload />
                    Upload version
                  </Button>
                )}
              </div>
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
                          {v.note && <div className="text-xs text-muted-foreground">{v.note}</div>}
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

          {manage && (
            <Panel title="Manage" className="xl:col-span-4" bodyClassName="px-0 pb-0">
              <div className="divide-y border-t">
                <SettingRow title="Edit details" description="Change its name and description.">
                  <Button variant="outline" size="sm" onClick={() => setEditing(true)}>
                    Edit
                  </Button>
                </SettingRow>
                {selected && (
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
              </div>
            </Panel>
          )}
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
                message={search.message}
                onSelectMessage={(message) => select({ message })}
              />
            )}
          </section>
        )}
      </div>

      <UploadDBCDialog
        orgID={org.id}
        database={d}
        open={uploading}
        onOpenChange={setUploading}
        onUploaded={(v) => select({ version: v.id, message: undefined })}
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
