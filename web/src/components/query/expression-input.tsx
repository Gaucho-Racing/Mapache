import { useMemo, useRef, useState } from 'react'
import type { CatalogFunction, QueryProblem } from '@/lib/query'
import { cn } from '@/lib/utils'

type Suggestion = { kind: 'signal' | 'function' | 'agg' | 'query'; insert: string; label: string; detail?: string }

const maxSuggestions = 12
const wordChars = /[A-Za-z0-9_.$]/

function tokenAt(value: string, caret: number) {
  let start = caret
  while (start > 0 && wordChars.test(value[start - 1])) start--
  return { start, text: value.slice(start, caret) }
}

function rank(text: string, needle: string) {
  if (text.startsWith(needle)) return 0
  if (text.split(/[._]/).some((part) => part.startsWith(needle))) return 1
  return text.includes(needle) ? 2 : -1
}

export function ExpressionInput({
  value,
  onChange,
  onSubmit,
  signals,
  functions,
  aggs,
  queryNames,
  problem,
  placeholder,
  label,
}: {
  value: string
  onChange: (value: string) => void
  onSubmit: () => void
  signals: string[]
  functions: CatalogFunction[]
  aggs: string[]
  queryNames: string[]
  problem?: QueryProblem | null
  placeholder?: string
  label: string
}) {
  const ref = useRef<HTMLInputElement>(null)
  const [caret, setCaret] = useState<number | null>(null)
  const [active, setActive] = useState(0)
  const [dismissed, setDismissed] = useState(false)

  const token = useMemo(() => (caret === null ? null : tokenAt(value, caret)), [value, caret])
  const suggestions = useMemo(() => {
    if (!token || dismissed) return []
    const needle = token.text.toLowerCase()
    if (needle.startsWith('$')) {
      return queryNames
        .filter((n) => `$${n}`.startsWith(needle))
        .map((n): Suggestion => ({ kind: 'query', insert: `$${n}`, label: `$${n}` }))
    }
    if (needle.length === 0) return []
    const afterAgg = /[a-z0-9]+:$/i.test(value.slice(0, token.start))
    const scored: [number, Suggestion][] = []
    for (const s of signals) {
      const r = rank(s, needle)
      if (r >= 0) scored.push([r, { kind: 'signal', insert: s, label: s }])
    }
    if (!afterAgg) {
      for (const f of functions) {
        const name = f.signature.slice(0, f.signature.indexOf('('))
        if (name.startsWith(needle)) {
          scored.push([0, { kind: 'function', insert: `${name}(`, label: f.signature, detail: f.doc }])
        }
      }
      for (const a of aggs) {
        if (a.startsWith(needle))
          scored.push([0, { kind: 'agg', insert: `${a}:`, label: `${a}:`, detail: 'Aggregation' }])
      }
    }
    const order = { function: 0, agg: 1, signal: 2, query: 3 }
    return scored
      .sort((a, b) => a[0] - b[0] || order[a[1].kind] - order[b[1].kind] || a[1].label.localeCompare(b[1].label))
      .slice(0, maxSuggestions)
      .map(([, s]) => s)
  }, [token, dismissed, value, signals, functions, aggs, queryNames])

  const open = suggestions.length > 0 && !(suggestions.length === 1 && suggestions[0].insert === token?.text)

  const accept = (s: Suggestion) => {
    if (!token || caret === null) return
    const next = value.slice(0, token.start) + s.insert + value.slice(caret)
    const at = token.start + s.insert.length
    onChange(next)
    setCaret(at)
    setActive(0)
    requestAnimationFrame(() => ref.current?.setSelectionRange(at, at))
  }

  const sync = () => {
    setCaret(ref.current?.selectionStart ?? null)
    setDismissed(false)
    setActive(0)
  }

  return (
    <div className="relative min-w-0 flex-1">
      <input
        ref={ref}
        value={value}
        aria-label={label}
        aria-invalid={problem ? true : undefined}
        placeholder={placeholder}
        spellCheck={false}
        autoComplete="off"
        onChange={(e) => {
          onChange(e.target.value)
          setCaret(e.target.selectionStart)
          setDismissed(false)
          setActive(0)
        }}
        onClick={sync}
        onFocus={sync}
        onBlur={() => setCaret(null)}
        onKeyDown={(e) => {
          if (open && e.key === 'ArrowDown') {
            e.preventDefault()
            setActive((i) => (i + 1) % suggestions.length)
          } else if (open && e.key === 'ArrowUp') {
            e.preventDefault()
            setActive((i) => (i - 1 + suggestions.length) % suggestions.length)
          } else if (open && (e.key === 'Tab' || (e.key === 'Enter' && !e.metaKey && !e.ctrlKey))) {
            e.preventDefault()
            accept(suggestions[active])
          } else if (open && e.key === 'Escape') {
            e.preventDefault()
            setDismissed(true)
          } else if (e.key === 'Enter') {
            e.preventDefault()
            onSubmit()
          }
        }}
        onKeyUp={(e) => {
          if (e.key === 'ArrowLeft' || e.key === 'ArrowRight' || e.key === 'Home' || e.key === 'End') sync()
        }}
        className={cn(
          'h-8 w-full rounded-md border bg-panel-raised px-2.5 font-mono text-[13px] outline-none placeholder:text-subtle-foreground focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50',
          problem && 'border-destructive',
        )}
      />
      {problem && (
        <p className="mt-1 font-mono text-[11px] text-destructive">
          {problem.pos !== undefined && <span className="text-muted-foreground">col {problem.pos + 1} · </span>}
          {problem.message}
        </p>
      )}
      {open && (
        <ul
          role="listbox"
          className="absolute top-9 left-0 z-50 max-h-72 w-full min-w-80 overflow-y-auto rounded-md border bg-popover p-1 text-popover-foreground shadow-md"
        >
          {suggestions.map((s, i) => (
            <li
              key={`${s.kind}:${s.label}`}
              role="option"
              aria-selected={i === active}
              onMouseDown={(e) => {
                e.preventDefault()
                accept(s)
              }}
              onMouseEnter={() => setActive(i)}
              className={cn(
                'flex cursor-default items-baseline gap-2 rounded-sm px-2 py-1',
                i === active && 'bg-accent',
              )}
            >
              <span className="w-14 shrink-0 text-[10px] text-muted-foreground">{s.kind}</span>
              <span className="truncate font-mono text-[12px]">{s.label}</span>
              {s.detail && <span className="ml-auto truncate pl-3 text-[11px] text-muted-foreground">{s.detail}</span>}
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
