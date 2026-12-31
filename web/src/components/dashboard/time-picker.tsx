import { Check, ChevronDown, ChevronLeft, ChevronRight, Clock, Globe, Pause, Play } from 'lucide-react'
import { Popover as PopoverPrimitive } from 'radix-ui'
import { useState } from 'react'
import { LiveDot } from '@/components/dashboard/status'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { formatDuration } from '@/lib/format'
import {
  durationLabel,
  durationToken,
  formatInstant,
  fromInput,
  isLive,
  label,
  maxLiveMs,
  parseDuration,
  quickRanges,
  resolve,
  shift,
  timezones,
  toInput,
  zoneAbbreviation,
  type Timeframe,
} from '@/lib/timeframe'
import { cn } from '@/lib/utils'

export type SessionRange = { id: string; name: string; from: number; to: number }

export function TimePicker({
  value,
  tz,
  sessions,
  onChange,
  onTzChange,
}: {
  value: Timeframe
  tz: string
  sessions: SessionRange[]
  onChange: (tf: Timeframe) => void
  onTzChange: (tz: string) => void
}) {
  const [open, setOpen] = useState(false)
  const session =
    value.kind === 'absolute' ? sessions.find((s) => s.from === value.from && s.to === value.to) : undefined
  const text = session ? session.name : label(value, tz)
  const streaming = isLive(value)
  const updating = value.kind === 'relative' && value.live

  const pick = (tf: Timeframe) => {
    onChange(tf)
    setOpen(false)
  }

  return (
    <div className="flex items-center gap-1">
      <PopoverPrimitive.Root open={open} onOpenChange={setOpen}>
        <PopoverPrimitive.Trigger asChild>
          <Button variant="outline" size="sm" className="h-8 max-w-[22rem] gap-2 px-2.5">
            {streaming ? <LiveDot className="size-1.5" /> : <Clock className="text-muted-foreground" />}
            <span className="truncate">{text}</span>
            <span className="font-mono text-[11px] text-muted-foreground">
              {zoneAbbreviation(tz, resolve(value).to)}
            </span>
            <ChevronDown className="text-muted-foreground" />
          </Button>
        </PopoverPrimitive.Trigger>
        <PopoverPrimitive.Portal>
          <PopoverPrimitive.Content
            align="end"
            sideOffset={6}
            className="z-50 flex w-[40rem] max-w-[calc(100vw-2rem)] overflow-hidden rounded-lg border bg-popover text-popover-foreground shadow-md"
          >
            <Relative value={value} onPick={pick} />
            <div className="flex min-w-0 flex-1 flex-col border-l">
              {sessions.length > 0 && (
                <div className="border-b p-2">
                  <p className="px-2 pt-1 pb-1.5 text-xs font-medium text-muted-foreground">Recent sessions</p>
                  {sessions.slice(0, 5).map((s) => (
                    <button
                      key={s.id}
                      type="button"
                      onClick={() => pick({ kind: 'absolute', from: s.from, to: s.to })}
                      className="flex w-full items-center gap-3 rounded-md px-2 py-1.5 text-left text-sm outline-none hover:bg-muted focus-visible:bg-muted"
                    >
                      <span className="min-w-0 flex-1 truncate">{s.name}</span>
                      <span className="shrink-0 font-mono text-[11px] text-muted-foreground tabular-nums">
                        {formatInstant(s.from, tz)} · {formatDuration((s.to - s.from) / 1000)}
                      </span>
                      {session?.id === s.id && <Check className="size-3.5 shrink-0" />}
                    </button>
                  ))}
                </div>
              )}
              <Custom key={`${tz}:${resolve(value).from}`} value={value} tz={tz} onPick={pick} />
              <div className="mt-auto flex items-center gap-2 border-t px-4 py-2.5 text-sm">
                <Globe className="size-3.5 text-muted-foreground" />
                <span className="text-muted-foreground">Timezone</span>
                <DropdownMenu>
                  <DropdownMenuTrigger className="ml-auto flex h-7 items-center gap-1.5 rounded-md px-2 text-sm font-medium outline-none hover:bg-muted focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=open]:bg-muted">
                    {timezones.find((z) => z.value === tz)?.label ?? tz}
                    <span className="font-mono text-[11px] font-normal text-muted-foreground">
                      {zoneAbbreviation(tz)}
                    </span>
                    <ChevronDown className="size-3.5 text-muted-foreground" />
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end" className="w-56">
                    {timezones.map((z) => (
                      <DropdownMenuItem key={z.value} onSelect={() => onTzChange(z.value)}>
                        <span className="flex-1">{z.label}</span>
                        <span className="font-mono text-[11px] text-muted-foreground">{zoneAbbreviation(z.value)}</span>
                        {z.value === tz && <Check />}
                      </DropdownMenuItem>
                    ))}
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
            </div>
          </PopoverPrimitive.Content>
        </PopoverPrimitive.Portal>
      </PopoverPrimitive.Root>

      <Button
        variant="outline"
        size="icon"
        className="size-8"
        aria-label={updating ? 'Pause updates' : 'Resume updates'}
        title={updating ? 'Pause updates' : 'Follow the latest data'}
        onClick={() => {
          if (updating) {
            const { from, to } = resolve(value)
            onChange({ kind: 'absolute', from, to })
          } else {
            const { from, to } = resolve(value)
            onChange({ kind: 'relative', ms: Math.max(60_000, Math.min(to - from, 90 * 86_400_000)), live: true })
          }
        }}
      >
        {updating ? <Pause /> : <Play />}
      </Button>
      <Button
        variant="outline"
        size="icon"
        className="size-8"
        aria-label="Earlier"
        onClick={() => onChange(shift(value, -1))}
      >
        <ChevronLeft />
      </Button>
      <Button
        variant="outline"
        size="icon"
        className="size-8"
        aria-label="Later"
        disabled={value.kind === 'relative'}
        onClick={() => onChange(shift(value, 1))}
      >
        <ChevronRight />
      </Button>
    </div>
  )
}

function Relative({ value, onPick }: { value: Timeframe; onPick: (tf: Timeframe) => void }) {
  const [text, setText] = useState('')
  const parsed = parseDuration(text)
  const apply = () => parsed && onPick({ kind: 'relative', ms: parsed, live: true })
  return (
    <div className="w-60 shrink-0 p-2">
      <form
        onSubmit={(e) => {
          e.preventDefault()
          apply()
        }}
      >
        <Input
          autoFocus
          value={text}
          onChange={(e) => setText(e.target.value)}
          placeholder="Past 3h, 45m, 2d…"
          aria-invalid={text.trim() !== '' && !parsed}
          className="h-8"
        />
      </form>
      <p className="px-2 pt-1.5 pb-1 text-[11px] text-muted-foreground">
        {text.trim() && parsed ? (
          `Past ${durationLabel(parsed)}${parsed > maxLiveMs ? ', updates every 30 s' : ', live'}`
        ) : text.trim() ? (
          'Try a number and a unit, like 90m'
        ) : (
          <span className="flex items-center gap-1.5">
            <span className="size-1.5 rounded-full bg-status-good" />
            Live; longer ranges refresh every 30 s
          </span>
        )}
      </p>
      <div className="mt-1">
        {quickRanges.map((token) => {
          const ms = parseDuration(token)!
          const active = value.kind === 'relative' && value.ms === ms
          return (
            <button
              key={token}
              type="button"
              onClick={() => onPick({ kind: 'relative', ms, live: true })}
              className={cn(
                'flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm outline-none hover:bg-muted focus-visible:bg-muted',
                active && 'bg-muted font-medium',
              )}
            >
              <span className="w-9 font-mono text-[11px] text-muted-foreground">{durationToken(ms)}</span>
              <span className="flex-1">Past {durationLabel(ms)}</span>
              {ms <= maxLiveMs && <span className="size-1.5 rounded-full bg-status-good" aria-label="Live" />}
            </button>
          )
        })}
      </div>
    </div>
  )
}

function Custom({ value, tz, onPick }: { value: Timeframe; tz: string; onPick: (tf: Timeframe) => void }) {
  const initial = resolve(value)
  const [from, setFrom] = useState(() => toInput(initial.from, tz))
  const [to, setTo] = useState(() => toInput(initial.to, tz))
  const f = fromInput(from, tz)
  const t = fromInput(to, tz)
  const problem = f === null || t === null ? 'Enter both times' : t <= f ? 'The end must be after the start' : null
  return (
    <form
      className="space-y-2 p-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (!problem && f !== null && t !== null) onPick({ kind: 'absolute', from: f, to: t })
      }}
    >
      <p className="text-xs font-medium text-muted-foreground">Custom range</p>
      <div className="grid grid-cols-[2.5rem_1fr] items-center gap-2 text-sm">
        <label htmlFor="tf-from" className="text-muted-foreground">
          From
        </label>
        <Input
          id="tf-from"
          type="datetime-local"
          value={from}
          onChange={(e) => setFrom(e.target.value)}
          className="h-8 font-mono text-xs"
        />
        <label htmlFor="tf-to" className="text-muted-foreground">
          To
        </label>
        <Input
          id="tf-to"
          type="datetime-local"
          value={to}
          onChange={(e) => setTo(e.target.value)}
          className="h-8 font-mono text-xs"
        />
      </div>
      <div className="flex items-center justify-end gap-3">
        {problem && from && to && <span className="text-xs text-destructive">{problem}</span>}
        <Button type="submit" size="sm" disabled={!!problem}>
          Apply
        </Button>
      </div>
    </form>
  )
}
