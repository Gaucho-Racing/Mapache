import { ArrowLeft } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { AutoHeight } from '@/components/app/auto-height'
import { DeviceKindIcon } from '@/components/app/device-kind'
import { Field, FormError } from '@/components/app/form'
import { Badge } from '@/components/ui/badge'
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
import { useCreateDevice, useRenameDevice, type Device, type DeviceKind } from '@/lib/core'
import { deviceKinds } from '@/lib/device-kinds'
import { cn } from '@/lib/utils'
import { useWhileOpen } from '@/hooks/use-while-open'

const comingSoon: DeviceKind[] = ['tcm']

const fromAppHints: Partial<Record<DeviceKind, { title: string; description: string }>> = {
  mobile: { title: 'Register phones from Mapache Mobile', description: 'Sign in on the phone and tap Register.' },
  wingest: {
    title: 'Register PCs from Mapache Wingest',
    description: 'Sign in to Mapache Wingest on the PC to register it.',
  },
}

type Step = 'pick' | 'custom'

export function DeviceDialog({
  orgID,
  device: current,
  open,
  onOpenChange,
}: {
  orgID: string
  device?: Device
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const device = useWhileOpen(open, current)
  const [step, setStep] = useState<Step>('pick')
  const [wasOpen, setWasOpen] = useState(open)
  if (open !== wasOpen) {
    setWasOpen(open)
    if (open) setStep('pick')
  }
  const wide = !device && step === 'pick'

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className={cn('overflow-hidden transition-[max-width] ease-out', wide ? 'sm:max-w-2xl' : 'sm:max-w-md')}
      >
        <AutoHeight>
          {device ? (
            <RenameForm orgID={orgID} device={device} onDone={() => onOpenChange(false)} />
          ) : (
            <AddDevice orgID={orgID} step={step} onStep={setStep} onDone={() => onOpenChange(false)} />
          )}
        </AutoHeight>
      </DialogContent>
    </Dialog>
  )
}

function AddDevice({
  orgID,
  step,
  onStep: setStep,
  onDone,
}: {
  orgID: string
  step: Step
  onStep: (step: Step) => void
  onDone: () => void
}) {
  const [entered, setEntered] = useState(false)

  if (step === 'custom') {
    return (
      <div key="custom" className="animate-in space-y-4 duration-200 fade-in slide-in-from-right-8">
        <DialogHeader>
          <div className="flex items-center gap-2">
            <Button
              variant="ghost"
              size="icon-sm"
              className="-ml-2"
              aria-label="Back to device types"
              onClick={() => {
                setEntered(true)
                setStep('pick')
              }}
            >
              <ArrowLeft />
            </Button>
            <DialogTitle>Custom device</DialogTitle>
          </div>
          <DialogDescription>Choose a recognizable name for this device.</DialogDescription>
        </DialogHeader>
        <CreateForm orgID={orgID} kind="custom" onDone={onDone} />
      </div>
    )
  }

  return (
    <div key="pick" className={cn('space-y-4', entered && 'animate-in duration-200 fade-in slide-in-from-left-8')}>
      <DialogHeader>
        <DialogTitle>Add device</DialogTitle>
        <DialogDescription>What will upload data to Mapache?</DialogDescription>
      </DialogHeader>
      <div className="grid gap-3 sm:grid-cols-2">
        {(Object.keys(deviceKinds) as DeviceKind[]).map((kind) => {
          const { label, description } = deviceKinds[kind]
          const soon = comingSoon.includes(kind)
          const fromApp = fromAppHints[kind]
          return (
            <button
              key={kind}
              type="button"
              onClick={() => {
                if (fromApp) toast(fromApp.title, { description: fromApp.description })
                else if (soon) toast(`${label} is coming soon`, { description: 'Add a custom device for now.' })
                else setStep('custom')
              }}
              className="group relative flex flex-col items-start gap-3 rounded-xl border bg-panel p-4 text-left transition-colors outline-none hover:border-foreground/20 hover:bg-panel-raised focus-visible:ring-2 focus-visible:ring-hud"
            >
              <DeviceKindIcon kind={kind} className="size-10 group-hover:text-foreground" />
              {(soon || fromApp) && (
                <Badge variant="outline" className="absolute top-4 right-4">
                  {fromApp ? 'In the app' : 'Coming soon'}
                </Badge>
              )}
              <div className="space-y-1">
                <div className="text-sm font-medium">{label}</div>
                <div className="text-xs text-muted-foreground">{description}</div>
              </div>
            </button>
          )
        })}
      </div>
    </div>
  )
}

function CreateForm({ orgID, kind, onDone }: { orgID: string; kind: DeviceKind; onDone: () => void }) {
  const create = useCreateDevice(orgID)
  const [name, setName] = useState('')

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        create.mutate({ kind, name }, { onSuccess: onDone })
      }}
    >
      <Field label="Name">
        <Input
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Data logger"
          required
          autoFocus
          maxLength={100}
        />
      </Field>
      <FormError error={create.error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={create.isPending}>
          Add device
        </Button>
      </DialogFooter>
    </form>
  )
}

function RenameForm({ orgID, device, onDone }: { orgID: string; device: Device; onDone: () => void }) {
  const rename = useRenameDevice(orgID)
  const [name, setName] = useState(device.name)

  return (
    <>
      <DialogHeader>
        <DialogTitle>Rename {device.name}</DialogTitle>
        <DialogDescription>Uploads it already sent stay attributed to it.</DialogDescription>
      </DialogHeader>
      <form
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          rename.mutate({ id: device.id, name }, { onSuccess: onDone })
        }}
      >
        <Field label="Name">
          <Input value={name} onChange={(e) => setName(e.target.value)} required autoFocus maxLength={100} />
        </Field>
        <FormError error={rename.error} />
        <DialogFooter>
          <Button type="button" variant="ghost" onClick={onDone}>
            Cancel
          </Button>
          <Button type="submit" disabled={rename.isPending}>
            Save
          </Button>
        </DialogFooter>
      </form>
    </>
  )
}
