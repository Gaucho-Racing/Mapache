import type { Latest, Query, QuerySource, Result, Series } from './query'

type Named = Series | Latest
type Request = {
  names: Set<string>
  controller: AbortController
  users: number
  settled: boolean
  result: Promise<Result>
}
type Entry = { request: Request; expires: number }

const MAX_ENTRIES = 4000

function split(query: Query): { group: string; names: string[] } {
  if (query.kind !== 'series' && query.kind !== 'latest') return { group: JSON.stringify(query), names: [''] }
  return { group: JSON.stringify({ ...query, names: null }), names: query.names }
}

// The only code that talks to the source. Everything asked for in one tick
// over the same window becomes one request, a signal is never requested twice,
// and widgets sharing a request get their new data together.
// shortcut: a pan asks for its whole window again, not just the new part;
// split windows into tiles once real queries are slow enough to show it.
export class QueryPlanner {
  private readonly cache = new Map<string, Entry>()
  private readonly open = new Map<string, Request>()
  private readonly source: QuerySource
  private readonly freshMs: number

  constructor(source: QuerySource, freshMs: number) {
    this.source = source
    this.freshMs = freshMs
  }

  async load(vehicleID: string, query: Query, signal: AbortSignal): Promise<Result> {
    signal.throwIfAborted()
    const { group, names } = split(query)
    const requests = new Set<Request>()
    for (const name of names) {
      const key = `${vehicleID}|${group}|${name}`
      let entry = this.cache.get(key)
      if (!entry || entry.expires < Date.now()) {
        entry = { request: this.join(vehicleID, group, query), expires: Date.now() + this.freshMs }
        entry.request.names.add(name)
      }
      this.cache.delete(key)
      this.cache.set(key, entry)
      requests.add(entry.request)
    }
    this.trim()
    for (const request of requests) this.retain(request, signal)
    const results = await Promise.all([...requests].map((r) => r.result))
    if (query.kind !== 'series' && query.kind !== 'latest') return results[0]
    const all = results.flat() as Named[]
    if (names.includes('*')) return all as Result
    const byName = new Map(all.map((s) => [s.name, s]))
    return names.flatMap((n) => byName.get(n) ?? []) as Result
  }

  private join(vehicleID: string, group: string, query: Query): Request {
    const key = `${vehicleID}|${group}`
    const waiting = this.open.get(key)
    if (waiting) return waiting
    const controller = new AbortController()
    const names = new Set<string>()
    const request: Request = {
      names,
      controller,
      users: 0,
      settled: false,
      // Sent after the current tick, once every widget has added what it needs.
      result: Promise.resolve().then(() => {
        this.open.delete(key)
        const batched = 'names' in query ? { ...query, names: names.has('*') ? ['*'] : [...names].sort() } : query
        return this.source.run(vehicleID, batched, controller.signal)
      }),
    }
    this.open.set(key, request)
    request.result.then(
      () => (request.settled = true),
      () => this.forget(request),
    )
    return request
  }

  // A request is cancelled only when nobody is waiting for it any more.
  private retain(request: Request, signal: AbortSignal) {
    if (request.settled) return
    request.users++
    signal.addEventListener(
      'abort',
      () => {
        request.users--
        if (request.users > 0 || request.settled) return
        this.forget(request)
        request.controller.abort()
      },
      { once: true },
    )
  }

  private forget(request: Request) {
    request.settled = true
    for (const [key, entry] of this.cache) if (entry.request === request) this.cache.delete(key)
    for (const [key, open] of this.open) if (open === request) this.open.delete(key)
  }

  private trim() {
    for (const key of this.cache.keys()) {
      if (this.cache.size <= MAX_ENTRIES) return
      this.cache.delete(key)
    }
  }
}
