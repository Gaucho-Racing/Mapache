import { formatCANID, type DBCDefinition, type DBCMessage, type DBCSignal, type Diagnostic } from '@/lib/can'

export type ChangeKind = 'added' | 'removed' | 'changed'
export type FieldChange = { field: string; before: string; after: string }

export type SignalDiff = {
  name: string
  kind: ChangeKind
  before: DBCSignal | null
  after: DBCSignal | null
  changes: FieldChange[]
}

export type MessageDiff = {
  key: string
  kind: ChangeKind
  before: DBCMessage | null
  after: DBCMessage | null
  changes: FieldChange[]
  signals: SignalDiff[]
}

export type Tally = { added: number; removed: number; changed: number }

export type DBCDiff = {
  messages: MessageDiff[]
  nodes: { added: string[]; removed: string[] }
  warnings: { added: Diagnostic[]; resolved: Diagnostic[] }
  messageTally: Tally
  signalTally: Tally
}

const empty: DBCDefinition = {
  version: '',
  bit_timing: null,
  comment: '',
  nodes: [],
  value_tables: [],
  messages: [],
  environment_variables: [],
  attribute_definitions: [],
  attributes: [],
  warnings: [],
}

const messageKey = (m: DBCMessage) => `${m.extended ? 'x' : 's'}${m.id}`

// diffDBC compares two parsed files. Messages are matched by ID, or by name
// when the ID changed; signals by name within their message.
export function diffDBC(before: DBCDefinition | null, after: DBCDefinition): DBCDiff {
  const old = before ?? empty
  const oldMessages = new Map((old.messages ?? []).map((m) => [messageKey(m), m]))
  const newMessages = new Map((after.messages ?? []).map((m) => [messageKey(m), m]))

  const pairs: [DBCMessage | null, DBCMessage | null][] = []
  const unmatchedOld = new Map<string, DBCMessage>()
  for (const [key, m] of oldMessages) {
    if (newMessages.has(key)) pairs.push([m, newMessages.get(key)!])
    else unmatchedOld.set(m.name, m)
  }
  for (const [key, m] of newMessages) {
    if (oldMessages.has(key)) continue
    const renumbered = unmatchedOld.get(m.name)
    if (renumbered) {
      unmatchedOld.delete(m.name)
      pairs.push([renumbered, m])
    } else {
      pairs.push([null, m])
    }
  }
  for (const m of unmatchedOld.values()) pairs.push([m, null])

  const messages = pairs
    .map(([b, a]) => diffMessage(b, a))
    .filter((d): d is MessageDiff => d !== null)
    .sort((x, y) => sortID(x) - sortID(y))

  const oldNodes = new Set((old.nodes ?? []).map((n) => n.name))
  const newNodes = new Set((after.nodes ?? []).map((n) => n.name))
  const oldWarnings = new Set((old.warnings ?? []).map((w) => w.message))
  const newWarnings = new Set((after.warnings ?? []).map((w) => w.message))

  const messageTally: Tally = { added: 0, removed: 0, changed: 0 }
  const signalTally: Tally = { added: 0, removed: 0, changed: 0 }
  for (const m of messages) {
    messageTally[m.kind]++
    for (const s of m.signals) signalTally[s.kind]++
  }

  return {
    messages,
    nodes: {
      added: [...newNodes].filter((n) => !oldNodes.has(n)),
      removed: [...oldNodes].filter((n) => !newNodes.has(n)),
    },
    warnings: {
      added: (after.warnings ?? []).filter((w) => !oldWarnings.has(w.message)),
      resolved: (old.warnings ?? []).filter((w) => !newWarnings.has(w.message)),
    },
    messageTally,
    signalTally,
  }
}

function sortID(d: MessageDiff) {
  const m = d.after ?? d.before!
  return m.id + (m.extended ? 2 ** 32 : 0)
}

function diffMessage(before: DBCMessage | null, after: DBCMessage | null): MessageDiff | null {
  const m = (after ?? before)!
  const key = messageKey(m)
  if (!before) {
    const signals = (after!.signals ?? []).map((s) => signalOnly('added', s))
    return { key, kind: 'added', before: null, after, changes: [], signals }
  }
  if (!after) {
    const signals = (before.signals ?? []).map((s) => signalOnly('removed', s))
    return { key, kind: 'removed', before, after: null, changes: [], signals }
  }

  const changes = fieldChanges([
    ['ID', formatCANID(before), formatCANID(after)],
    ['Name', before.name, after.name],
    ['Length', `${before.size} bytes`, `${after.size} bytes`],
    ['Sent by', before.transmitter || 'no node', after.transmitter || 'no node'],
    ['Also sent by', list(before.transmitters), list(after.transmitters)],
    ['Cycle time', cycle(before), cycle(after)],
    ['Frame', before.fd ? 'CAN FD' : 'Classic CAN', after.fd ? 'CAN FD' : 'Classic CAN'],
    ['Comment', before.comment, after.comment],
  ])

  const oldSignals = new Map((before.signals ?? []).map((s) => [s.name, s]))
  const newSignals = new Map((after.signals ?? []).map((s) => [s.name, s]))
  const signals: SignalDiff[] = []
  for (const s of after.signals ?? []) {
    const prev = oldSignals.get(s.name)
    if (!prev) {
      signals.push(signalOnly('added', s))
      continue
    }
    const fields = signalChanges(prev, s)
    if (fields.length) signals.push({ name: s.name, kind: 'changed', before: prev, after: s, changes: fields })
  }
  for (const s of before.signals ?? []) if (!newSignals.has(s.name)) signals.push(signalOnly('removed', s))

  if (changes.length === 0 && signals.length === 0) return null
  return { key, kind: 'changed', before, after, changes, signals }
}

function signalOnly(kind: 'added' | 'removed', s: DBCSignal): SignalDiff {
  return { name: s.name, kind, before: kind === 'removed' ? s : null, after: kind === 'added' ? s : null, changes: [] }
}

function signalChanges(a: DBCSignal, b: DBCSignal) {
  return fieldChanges([
    ['Stored as', a.mapache_signal, b.mapache_signal],
    ['Bits', bits(a), bits(b)],
    ['Type', valueType(a), valueType(b)],
    ['Scaling', scaling(a), scaling(b)],
    ['Range', range(a), range(b)],
    ['Unit', a.unit || 'none', b.unit || 'none'],
    ['Multiplexing', mux(a), mux(b)],
    ['Read by', list(a.receivers), list(b.receivers)],
    ['Values', values(a), values(b)],
    [
      'Start value',
      a.start_value === null ? 'none' : String(a.start_value),
      b.start_value === null ? 'none' : String(b.start_value),
    ],
    ['Comment', a.comment, b.comment],
    ['Decoded', a.decodable ? 'yes' : 'no', b.decodable ? 'yes' : 'no'],
  ])
}

function fieldChanges(rows: [string, string, string][]): FieldChange[] {
  return rows
    .filter(([, before, after]) => before !== after)
    .map(([field, before, after]) => ({ field, before, after }))
}

export function describeSignal(s: DBCSignal) {
  const parts = [bits(s), valueType(s), scaling(s)]
  if (s.unit) parts.push(s.unit)
  const m = mux(s)
  if (m !== 'none') parts.push(m)
  return parts.join(' · ')
}

const list = (items: string[] | null) => (items?.length ? [...items].sort().join(', ') : 'none')
const cycle = (m: DBCMessage) => (m.cycle_time_ms ? `${m.cycle_time_ms} ms` : 'none')
const bits = (s: DBCSignal) =>
  `${s.size} ${s.size === 1 ? 'bit' : 'bits'} at ${s.start_bit}, ${s.byte_order === 'little_endian' ? 'Intel' : 'Motorola'}`
const valueType = (s: DBCSignal) =>
  s.value_type === 'integer' ? (s.signed ? 'signed' : 'unsigned') : s.value_type === 'float' ? 'float' : 'double'
const scaling = (s: DBCSignal) => `×${s.factor} ${s.offset < 0 ? '−' : '+'} ${Math.abs(s.offset)}`
const range = (s: DBCSignal) => (s.min === 0 && s.max === 0 ? 'none' : `${s.min} to ${s.max}`)
const values = (s: DBCSignal) =>
  s.value_descriptions?.length ? s.value_descriptions.map((v) => `${v.value} ${v.description}`).join(', ') : 'none'

function mux(s: DBCSignal) {
  const parts: string[] = []
  if (s.multiplexer) parts.push('switch')
  if (s.multiplex_ranges?.length) {
    parts.push(
      s.multiplex_ranges
        .map((r) => `when ${r.switch} ${r.low === r.high ? `= ${r.low}` : `in ${r.low}–${r.high}`}`)
        .join(', '),
    )
  } else if (s.multiplex_value !== null) {
    parts.push(`when switch = ${s.multiplex_value}`)
  }
  return parts.length ? parts.join(', ') : 'none'
}
