import type { ReactNode } from 'react'
import { FormError } from '@/components/app/form'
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
import { useWhileOpen } from '@/hooks/use-while-open'

export type KafkaTarget = { deviceName: string; vehicleName: string; keyID: string }

export function KafkaDialog({
  target: current,
  pending,
  error,
  onEnable,
  onClose,
}: {
  target: KafkaTarget | null
  pending: boolean
  error: unknown
  onEnable: () => void
  onClose: () => void
}) {
  const target = useWhileOpen(current !== null, current)
  const keyID = target?.keyID ?? ''

  return (
    <Dialog open={current !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            Enable Kafka ingest <Badge variant="beta">Beta</Badge>
          </DialogTitle>
          <DialogDescription>
            Lets {target?.deviceName} produce signals for {target?.vehicleName} to Kafka with its existing upload key,
            alongside HTTP and MQTT.
          </DialogDescription>
        </DialogHeader>

        <div className="min-w-0 space-y-4 text-sm">
          <p className="rounded-lg border border-gr-purple/30 bg-gr-purple/8 px-3 py-2.5 text-muted-foreground">
            <span className="font-medium text-foreground">Kafka ingest is in beta.</span> It may change and isn't ready
            for production telemetry yet.
          </p>

          <Step title="Topics it creates">
            <Topic name={`ingest.${keyID}.signals`}>Produce signals here. Only this key can write to it.</Topic>
            <Topic name={`ingest.${keyID}.frames`}>
              Produce raw CAN frames here, decoded with the vehicle&apos;s CAN Database. Only this key can write to it.
            </Topic>
            <Topic name={`ingest.${keyID}.errors`}>
              Read reports here about rejected signals and unreadable records. Messages are kept for an hour.
            </Topic>
            <Topic name={`${keyID}…`}>Consumer group names must start with the key ID.</Topic>
          </Step>

          <Step title="Authenticate">
            <p className="text-muted-foreground">
              Exchange the upload key for an access token, then connect to the broker with SASL OAUTHBEARER, presenting
              the token. Tokens last 15 minutes, so fetch a new one and re-authenticate before it expires.
            </p>
            <Code>{`POST /api/auth/token\n{"api_key": "${keyID}.<secret>"}`}</Code>
          </Step>

          <Step title="Publish">
            <p className="text-muted-foreground">
              Each record's value is the same JSON as an HTTP upload, with <span className="font-mono">ts</span> in Unix
              microseconds.
            </p>
            <Code>{`{"signals": [{\n  "name": "inverter.motor_temp",\n  "ts": 1767225600000000,\n  "value": 61.5\n}]}`}</Code>
          </Step>

          <p className="text-xs text-muted-foreground">
            Replacing the key moves Kafka to the new key's topics. Turning Kafka off cuts off the key's Kafka clients
            right away.
          </p>
          <FormError error={error} />
        </div>

        <DialogFooter>
          <Button type="button" variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button type="button" disabled={pending} onClick={onEnable}>
            Enable Kafka ingest
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function Step({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="min-w-0 space-y-2">
      <h3 className="font-medium">{title}</h3>
      {children}
    </section>
  )
}

function Topic({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div className="space-y-0.5">
      <div className="font-mono text-xs break-all">{name}</div>
      <div className="text-xs text-muted-foreground">{children}</div>
    </div>
  )
}

function Code({ children }: { children: string }) {
  return (
    <pre className="overflow-x-auto rounded-md border bg-panel-raised px-3 py-2 font-mono text-xs leading-relaxed">
      {children}
    </pre>
  )
}
