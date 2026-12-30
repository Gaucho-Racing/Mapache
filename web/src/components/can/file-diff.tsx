import { structuredPatch } from 'diff'
import { useMemo } from 'react'
import { cn } from '@/lib/utils'

const context = 3

type Line = { kind: 'context' | 'added' | 'removed'; text: string; old: number | null; new: number | null }

// FileDiff shows a unified line diff of two DBC files, with each hunk's
// changed lines and a few lines of context around them.
export function FileDiff({
  before,
  after,
  beforeName,
  afterName,
}: {
  before: string
  after: string
  beforeName: string
  afterName: string
}) {
  const hunks = useMemo(() => {
    const patch = structuredPatch(beforeName, afterName, normalize(before), normalize(after), '', '', { context })
    return patch.hunks.map((h) => {
      let oldLine = h.oldStart
      let newLine = h.newStart
      const lines: Line[] = []
      for (const raw of h.lines) {
        const mark = raw[0]
        const text = raw.slice(1)
        if (mark === '+') lines.push({ kind: 'added', text, old: null, new: newLine++ })
        else if (mark === '-') lines.push({ kind: 'removed', text, old: oldLine++, new: null })
        else if (mark === ' ') lines.push({ kind: 'context', text, old: oldLine++, new: newLine++ })
      }
      return { header: `@@ −${h.oldStart},${h.oldLines} +${h.newStart},${h.newLines} @@`, lines }
    })
  }, [before, after, beforeName, afterName])

  const added = hunks.reduce((n, h) => n + h.lines.filter((l) => l.kind === 'added').length, 0)
  const removed = hunks.reduce((n, h) => n + h.lines.filter((l) => l.kind === 'removed').length, 0)

  return (
    <section className="overflow-hidden rounded-xl border bg-panel shadow-xs">
      <header className="flex h-11 items-center gap-3 border-b px-4 font-mono text-xs">
        <span className="truncate text-muted-foreground">{beforeName}</span>
        <span className="text-subtle-foreground">→</span>
        <span className="truncate">{afterName}</span>
        <span className="ml-auto flex shrink-0 gap-2 tabular-nums">
          <span className="text-diff-added">+{added}</span>
          <span className="text-diff-removed">−{removed}</span>
        </span>
      </header>
      {hunks.length === 0 ? (
        <p className="p-4 text-sm text-muted-foreground">The files are identical apart from line endings.</p>
      ) : (
        <div className="max-h-[48rem] overflow-auto">
          <table className="w-full border-collapse font-mono text-xs">
            <tbody>
              {hunks.map((h, i) => (
                <HunkRows key={i} header={h.header} lines={h.lines} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}

function HunkRows({ header, lines }: { header: string; lines: Line[] }) {
  return (
    <>
      <tr className="bg-muted/40 text-subtle-foreground">
        <td colSpan={3} className="px-4 py-1">
          {header}
        </td>
      </tr>
      {lines.map((l, i) => (
        <tr
          key={i}
          className={cn(l.kind === 'added' && 'bg-diff-added/10', l.kind === 'removed' && 'bg-diff-removed/10')}
        >
          <td className="w-12 border-r px-2 text-right text-subtle-foreground tabular-nums select-none">
            {l.old ?? ''}
          </td>
          <td className="w-12 border-r px-2 text-right text-subtle-foreground tabular-nums select-none">
            {l.new ?? ''}
          </td>
          <td className="px-3 whitespace-pre">
            <span
              className={cn(
                'mr-2 select-none',
                l.kind === 'added' && 'text-diff-added',
                l.kind === 'removed' && 'text-diff-removed',
                l.kind === 'context' && 'text-transparent',
              )}
            >
              {l.kind === 'added' ? '+' : l.kind === 'removed' ? '−' : ' '}
            </span>
            {l.text}
          </td>
        </tr>
      ))}
    </>
  )
}

function normalize(text: string) {
  return text.replace(/\r\n?/g, '\n')
}
