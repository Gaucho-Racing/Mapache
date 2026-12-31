export type Timeframe =
  { kind: 'relative'; ms: number; live: boolean } | { kind: 'absolute'; from: number; to: number; label?: string }

export const maxLiveMs = 6 * 3_600_000

const units: Record<string, number> = { s: 1_000, m: 60_000, h: 3_600_000, d: 86_400_000, w: 604_800_000 }
const unitNames: Record<string, string> = { s: 'second', m: 'minute', h: 'hour', d: 'day', w: 'week' }

export const quickRanges = ['5m', '15m', '1h', '4h', '12h', '1d', '2d', '7d']

export function parseDuration(text: string): number | null {
  const m = /^\s*(?:last|past)?\s*(\d+(?:\.\d+)?)\s*(s|m|h|d|w)\w*\s*$/i.exec(text)
  if (!m) return null
  const ms = Number(m[1]) * units[m[2].toLowerCase()]
  return ms >= 60_000 && ms <= 90 * 86_400_000 ? ms : null
}

export function durationLabel(ms: number) {
  for (const u of ['w', 'd', 'h', 'm', 's']) {
    const n = ms / units[u]
    if (Number.isInteger(n) && n >= 1) return `${n} ${unitNames[u]}${n === 1 ? '' : 's'}`
  }
  return `${Math.round(ms / 60_000)} minutes`
}

// durationToken is the shortest form of a span the query engine accepts as a
// live window, such as 15m or 4h.
export function durationToken(ms: number) {
  for (const u of ['d', 'h', 'm', 's']) {
    const n = ms / units[u]
    if (Number.isInteger(n)) return `${n}${u}`
  }
  return `${Math.round(ms / 1000)}s`
}

export function resolve(tf: Timeframe, now = Date.now()) {
  return tf.kind === 'relative' ? { from: now - tf.ms, to: now } : { from: tf.from, to: tf.to }
}

export const isLive = (tf: Timeframe) => tf.kind === 'relative' && tf.live && tf.ms <= maxLiveMs

export function encode(tf: Timeframe) {
  if (tf.kind === 'relative') return `${durationToken(tf.ms)}${tf.live ? '' : ':paused'}`
  return `${tf.from}-${tf.to}`
}

export function decode(text: string | undefined): Timeframe | null {
  if (!text) return null
  const abs = /^(\d{12,14})-(\d{12,14})$/.exec(text)
  if (abs) {
    const from = Number(abs[1])
    const to = Number(abs[2])
    return to > from ? { kind: 'absolute', from, to } : null
  }
  const [span, flag] = text.split(':')
  const ms = parseDuration(span)
  return ms ? { kind: 'relative', ms, live: flag !== 'paused' } : null
}

export const timezones = [
  { value: 'local', label: 'Browser time' },
  { value: 'UTC', label: 'UTC' },
  { value: 'America/Los_Angeles', label: 'Pacific' },
  { value: 'America/Denver', label: 'Mountain' },
  { value: 'America/Chicago', label: 'Central' },
  { value: 'America/New_York', label: 'Eastern' },
  { value: 'Europe/London', label: 'London' },
  { value: 'Europe/Berlin', label: 'Central Europe' },
  { value: 'Asia/Tokyo', label: 'Tokyo' },
]

export const zoneOf = (tz: string) => (tz === 'local' ? undefined : tz)

export function zoneAbbreviation(tz: string, at = Date.now()) {
  const parts = new Intl.DateTimeFormat(undefined, { timeZone: zoneOf(tz), timeZoneName: 'short' }).formatToParts(at)
  return parts.find((p) => p.type === 'timeZoneName')?.value ?? ''
}

function offsetMs(tz: string, at: number) {
  const parts = Object.fromEntries(
    new Intl.DateTimeFormat('en-US', {
      timeZone: zoneOf(tz),
      hourCycle: 'h23',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    })
      .formatToParts(at)
      .map((p) => [p.type, p.value]),
  )
  const wall = Date.UTC(+parts.year, +parts.month - 1, +parts.day, +parts.hour, +parts.minute, +parts.second)
  return wall - Math.floor(at / 1000) * 1000
}

// toInput and fromInput convert between instants and the wall-clock text of
// a datetime-local field, read in the chosen timezone.
export function toInput(ms: number, tz: string) {
  const d = new Date(ms + offsetMs(tz, ms))
  return d.toISOString().slice(0, 16)
}

export function fromInput(text: string, tz: string): number | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})$/.exec(text)
  if (!m) return null
  const wall = Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5])
  const guess = wall - offsetMs(tz, wall)
  return wall - offsetMs(tz, guess)
}

export function formatInstant(ms: number, tz: string, withDate = true) {
  return new Intl.DateTimeFormat(undefined, {
    timeZone: zoneOf(tz),
    ...(withDate ? { month: 'short', day: 'numeric' } : {}),
    hour: 'numeric',
    minute: '2-digit',
  }).format(ms)
}

export function label(tf: Timeframe, tz: string) {
  if (tf.kind === 'relative') return `Past ${durationLabel(tf.ms)}`
  if (tf.label) return tf.label
  const sameDay = formatInstant(tf.from, tz).split(',')[0] === formatInstant(tf.to, tz).split(',')[0]
  return `${formatInstant(tf.from, tz)} – ${formatInstant(tf.to, tz, !sameDay)}`
}

export function shift(tf: Timeframe, direction: -1 | 1, now = Date.now()): Timeframe {
  const { from, to } = resolve(tf, now)
  const span = to - from
  const nextTo = Math.min(now, to + direction * span)
  return { kind: 'absolute', from: nextTo - span, to: nextTo }
}
