const dateFormat = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', year: 'numeric' })
const relativeFormat = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' })

export function formatDate(iso: string) {
  return dateFormat.format(new Date(iso))
}

export function formatRelative(iso: string) {
  const days = Math.round((Date.parse(iso) - Date.now()) / 86_400_000)
  if (Math.abs(days) >= 1) return relativeFormat.format(days, 'day')
  const hours = Math.round((Date.parse(iso) - Date.now()) / 3_600_000)
  return relativeFormat.format(hours, 'hour')
}

export function slugify(text: string) {
  return text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 40)
    .replace(/-+$/, '')
}

export function formatAgo(iso: string, now = Date.now()) {
  const seconds = Math.round((Date.parse(iso) - now) / 1000)
  const abs = Math.abs(seconds)
  if (abs < 60) return relativeFormat.format(seconds, 'second')
  if (abs < 3600) return relativeFormat.format(Math.round(seconds / 60), 'minute')
  if (abs < 86_400) return relativeFormat.format(Math.round(seconds / 3600), 'hour')
  return relativeFormat.format(Math.round(seconds / 86_400), 'day')
}

const compactFormat = new Intl.NumberFormat(undefined, { notation: 'compact', maximumFractionDigits: 1 })
const countFormat = new Intl.NumberFormat()

export function formatCompact(n: number) {
  return compactFormat.format(n)
}

export function formatCount(n: number) {
  return countFormat.format(n)
}

const byteUnits = ['B', 'KB', 'MB', 'GB', 'TB']

export function formatBytes(n: number): [string, string] {
  let value = n
  let unit = 0
  while (value >= 1000 && unit < byteUnits.length - 1) {
    value /= 1000
    unit++
  }
  return [value.toFixed(value < 10 && unit > 0 ? 1 : 0), byteUnits[unit]]
}
