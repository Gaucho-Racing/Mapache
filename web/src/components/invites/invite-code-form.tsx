import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

export function InviteCodeForm({
  value,
  onChange,
  onSubmit,
  submitLabel = 'Continue',
  buttonClassName,
}: {
  value: string
  onChange: (value: string) => void
  onSubmit: (code: string) => void
  submitLabel?: string
  buttonClassName?: string
}) {
  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (value.trim()) onSubmit(value.trim().toUpperCase())
      }}
    >
      <Input
        className="h-10 text-center font-mono tracking-[0.2em] uppercase placeholder:tracking-normal placeholder:normal-case"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder="XXXX-XXXX-XXXX"
        autoComplete="off"
        autoCapitalize="characters"
        spellCheck={false}
        autoFocus
        maxLength={20}
        aria-label="Invite code"
      />
      <Button type="submit" className={cn('w-full', buttonClassName)} disabled={!value.trim()}>
        {submitLabel}
      </Button>
    </form>
  )
}
