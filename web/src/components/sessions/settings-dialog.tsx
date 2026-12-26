import { useQuery } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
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
import { Input } from '@/components/ui/input'
import { sessionSettingsQuery, useSaveSessionSettings, type SessionSettings } from '@/lib/sessions'

export function SettingsDialog({
  orgId,
  vehicleId,
  open,
  onOpenChange,
}: {
  orgId: string
  vehicleId: string
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const settings = useQuery({ ...sessionSettingsQuery(orgId, vehicleId), enabled: open })
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Session detection</DialogTitle>
          <DialogDescription>
            Sessions are found from this car’s data and its universal GPS signals. Saving looks through all of its data
            again; sessions someone edited or added by hand are kept as they are.
          </DialogDescription>
        </DialogHeader>
        <FormError error={settings.error} />
        {settings.data && (
          <SettingsForm
            orgId={orgId}
            vehicleId={vehicleId}
            settings={settings.data}
            onDone={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

function SettingsForm({
  orgId,
  vehicleId,
  settings,
  onDone,
}: {
  orgId: string
  vehicleId: string
  settings: SessionSettings
  onDone: () => void
}) {
  const save = useSaveSessionSettings(orgId, vehicleId)
  const [gap, setGap] = useState(settings.gap_seconds === null ? null : String(settings.gap_seconds / 60))
  const [stationary, setStationary] = useState(
    settings.stationary_seconds === null ? null : String(settings.stationary_seconds / 60),
  )
  const [radius, setRadius] = useState(String(settings.stationary_meters))
  const [jump, setJump] = useState(settings.jump_meters === null ? null : String(settings.jump_meters / 1000))
  const [minimum, setMinimum] = useState(String(settings.min_seconds))

  return (
    <form
      className="space-y-1"
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate(
          {
            gap_seconds: gap === null ? null : Math.round(Number(gap) * 60),
            stationary_seconds: stationary === null ? null : Math.round(Number(stationary) * 60),
            stationary_meters: Number(radius),
            jump_meters: jump === null ? null : Number(jump) * 1000,
            min_seconds: Math.round(Number(minimum)),
          },
          { onSuccess: onDone },
        )
      }}
    >
      <Rule
        title="Data gap"
        description="End a session when no data arrives for this long."
        enabled={gap !== null}
        onEnabled={(on) => setGap(on ? '10' : null)}
      >
        <NumberInput value={gap ?? ''} onChange={setGap} unit="min" min={0.1} />
      </Rule>
      <Rule
        title="Parked"
        description="End a session when the car stays within a radius for this long."
        enabled={stationary !== null}
        onEnabled={(on) => setStationary(on ? '5' : null)}
      >
        <NumberInput value={stationary ?? ''} onChange={setStationary} unit="min" min={0.1} />
        <NumberInput value={radius} onChange={setRadius} unit="m" min={1} />
      </Rule>
      <Rule
        title="Position jump"
        description="Split where the position moves further than this between two readings."
        enabled={jump !== null}
        onEnabled={(on) => setJump(on ? '2' : null)}
      >
        <NumberInput value={jump ?? ''} onChange={setJump} unit="km" min={0.01} />
      </Rule>
      <Rule title="Shortest session" description="Drop anything shorter than this.">
        <NumberInput value={minimum} onChange={setMinimum} unit="s" min={0} />
      </Rule>
      <FormError error={save.error} className="pt-3" />
      <DialogFooter className="pt-4">
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={save.isPending}>
          Save and detect again
        </Button>
      </DialogFooter>
    </form>
  )
}

function Rule({
  title,
  description,
  enabled,
  onEnabled,
  children,
}: {
  title: string
  description: string
  enabled?: boolean
  onEnabled?: (on: boolean) => void
  children: ReactNode
}) {
  const on = enabled ?? true
  return (
    <div className="flex items-start justify-between gap-4 border-b py-3 last-of-type:border-b-0">
      <label className="flex min-w-0 gap-3">
        {onEnabled && <Checkbox className="mt-0.5" checked={on} onCheckedChange={(v) => onEnabled(v === true)} />}
        <span>
          <span className="block text-sm font-medium">{title}</span>
          <span className="block text-xs text-muted-foreground">{description}</span>
        </span>
      </label>
      <div className="flex shrink-0 gap-2">
        {on ? children : <span className="text-xs text-muted-foreground">Off</span>}
      </div>
    </div>
  )
}

function NumberInput({
  value,
  onChange,
  unit,
  min,
}: {
  value: string
  onChange: (value: string) => void
  unit: string
  min: number
}) {
  return (
    <div className="flex items-center gap-1.5">
      <Input
        type="number"
        step="any"
        min={min}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        required
        className="w-20 text-right font-mono tabular-nums"
      />
      <span className="w-6 text-xs text-muted-foreground">{unit}</span>
    </div>
  )
}
