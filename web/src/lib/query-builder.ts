import type { CatalogFunction } from '@/lib/query'

export type BuilderFilter = { key: string; value: string; negate: boolean }
export type BuilderStep = { fn: string; args: string[] }

export type Built = {
  agg: string
  signal: string
  filters: BuilderFilter[]
  interval: string
  fill: string
  steps: BuilderStep[]
}

export const emptyBuilt = (signal = ''): Built => ({
  agg: 'avg',
  signal,
  filters: [],
  interval: '',
  fill: '',
  steps: [],
})

// A function can sit in the builder's chain when it transforms one series
// and its other parameters are constants (numbers, windows or series given
// as numbers). Functions over several series or modes stay in formulas.
export function chainable(f: CatalogFunction) {
  return /^s[nws]*$/.test(f.params) && nameOf(f) !== 'if'
}

export const nameOf = (f: CatalogFunction) => f.signature.slice(0, f.signature.indexOf('('))

export function argNames(f: CatalogFunction) {
  const inner = f.signature.slice(f.signature.indexOf('(') + 1, f.signature.lastIndexOf(')'))
  return inner
    .split(',')
    .map((s) => s.trim())
    .slice(1)
}

export function defaultArgs(f: CatalogFunction) {
  const required = f.params.length - f.optional
  return [...f.params.slice(1)].map((kind, i) => (i + 1 >= required ? '' : kind === 'w' ? '10' : '0'))
}

const bareValue = /^[A-Za-z0-9_]+$/

function filterText(filters: BuilderFilter[]) {
  if (filters.length === 0) return ''
  const parts = filters.map((f) => {
    const value = bareValue.test(f.value) ? f.value : `"${f.value.replace(/"/g, '')}"`
    return `${f.negate ? '!' : ''}${f.key}:${value}`
  })
  return `{${parts.join(',')}}`
}

export function toExpr(b: Built) {
  if (!b.signal) return ''
  let expr = b.interval
    ? `${b.signal}${filterText(b.filters)}.rollup(${b.agg}, ${b.interval})`
    : `${b.agg}:${b.signal}${filterText(b.filters)}`
  if (b.fill) expr += `.fill(${b.fill})`
  for (const s of b.steps) {
    const args = [...s.args]
    while (args.length && args[args.length - 1].trim() === '') args.pop()
    expr = `${s.fn}(${[expr, ...args.map((a) => a.trim() || '0')].join(', ')})`
  }
  return expr
}

type Token = { kind: 'word' | 'number' | 'string' | 'op'; text: string }

function lex(src: string): Token[] | null {
  const out: Token[] = []
  let i = 0
  while (i < src.length) {
    const c = src[i]
    if (/\s/.test(c)) {
      i++
      continue
    }
    const number = /^\d+(\.\d+)?(us|ms|s|m|h|d)?(?![A-Za-z0-9_])/.exec(src.slice(i))
    if (number) {
      out.push({ kind: 'number', text: number[0] })
      i += number[0].length
      continue
    }
    const word = /^[A-Za-z_][A-Za-z0-9_]*/.exec(src.slice(i))
    if (word) {
      out.push({ kind: 'word', text: word[0] })
      i += word[0].length
      continue
    }
    if (c === '"' || c === "'") {
      const end = src.indexOf(c, i + 1)
      if (end < 0) return null
      out.push({ kind: 'string', text: src.slice(i + 1, end) })
      i = end + 1
      continue
    }
    if ('(){},:.!-'.includes(c)) {
      out.push({ kind: 'op', text: c })
      i++
      continue
    }
    return null
  }
  return out
}

// fromExpr reads an expression back into the builder, or returns null when it
// uses anything the builder can't show (operators, $queries, several signals).
export function fromExpr(src: string, aggs: string[], functions: CatalogFunction[]): Built | null {
  if (!src.trim()) return emptyBuilt()
  const tokens = lex(src)
  if (!tokens) return null
  const fns = new Map(functions.filter(chainable).map((f) => [nameOf(f), f]))
  let p = 0
  const peek = (o = 0) => tokens[p + o]
  const isOp = (t: Token | undefined, text: string) => t?.kind === 'op' && t.text === text
  const expect = (text: string) => {
    if (!isOp(peek(), text)) throw new Error()
    p++
  }

  const literal = () => {
    let text = ''
    if (isOp(peek(), '-')) {
      p++
      text = '-'
    }
    const t = peek()
    if (t?.kind !== 'number') throw new Error()
    p++
    return text + t.text
  }

  const ref = (): Built => {
    const b = emptyBuilt()
    if (peek()?.kind === 'word' && isOp(peek(1), ':') && aggs.includes(peek()!.text.toLowerCase())) {
      b.agg = peek()!.text.toLowerCase()
      p += 2
    }
    const first = peek()
    if (first?.kind !== 'word') throw new Error()
    p++
    const parts = [first.text]
    while (isOp(peek(), '.') && peek(1)?.kind === 'word' && !isOp(peek(2), '(')) {
      parts.push(peek(1)!.text)
      p += 2
    }
    b.signal = parts.join('.')
    if (isOp(peek(), '{')) {
      p++
      while (!isOp(peek(), '}')) {
        const negate = isOp(peek(), '!')
        if (negate) p++
        const key = peek()
        if (key?.kind !== 'word') throw new Error()
        p++
        expect(':')
        const value = peek()
        if (!value || (value.kind !== 'word' && value.kind !== 'string' && value.kind !== 'number')) throw new Error()
        p++
        b.filters.push({ key: key.text, value: value.text, negate })
        if (isOp(peek(), ',')) p++
        else if (!isOp(peek(), '}')) throw new Error()
      }
      p++
    }
    while (isOp(peek(), '.')) {
      const method = peek(1)?.text
      p += 2
      expect('(')
      if (method === 'rollup') {
        const agg = peek()
        if (agg?.kind !== 'word' || !aggs.includes(agg.text)) throw new Error()
        b.agg = agg.text
        p++
        if (isOp(peek(), ',')) {
          p++
          b.interval = literal()
        }
      } else if (method === 'fill') {
        const mode = peek()
        if (!mode) throw new Error()
        b.fill = mode.text === '0' ? 'zero' : mode.text
        p++
      } else {
        throw new Error()
      }
      expect(')')
    }
    return b
  }

  const expr = (): Built => {
    const t = peek()
    if (t?.kind === 'word' && isOp(peek(1), '(')) {
      const f = fns.get(t.text.toLowerCase())
      if (!f) throw new Error()
      p += 2
      const inner = expr()
      const args: string[] = []
      while (isOp(peek(), ',')) {
        p++
        args.push(literal())
      }
      expect(')')
      if (args.length < f.params.length - 1 - f.optional || args.length > f.params.length - 1) throw new Error()
      inner.steps.push({ fn: nameOf(f), args })
      return inner
    }
    return ref()
  }

  try {
    const b = expr()
    return p === tokens.length ? b : null
  } catch {
    return null
  }
}
