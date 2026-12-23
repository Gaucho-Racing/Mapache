// The saved dashboard document. It names widget versions, their params and
// where they sit, never a session or vehicle, so one layout opens on any car.

export const DOC_SCHEMA = 1
export const GRID_COLUMNS = 12
// Rows are drawn whether or not anything is in them, so a layout from outside
// must not be able to ask for millions.
export const MAX_HEIGHT = 100
const MAX_ROW = 100_000

export type GridRect = { x: number; y: number; w: number; h: number }

export type WidgetPlacement = {
  key: string
  // Always id@version, so a published widget update never changes a saved dashboard.
  use: string
  params: Record<string, unknown>
  at: GridRect
}

export type DashboardDocument = { widgets: WidgetPlacement[] }

export class DocumentError extends Error {}

const USE = /^(gr|team|me)\.[a-z0-9-]+(\.[a-z0-9-]+)*@\d+\.\d+\.\d+$/

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const isCount = (v: unknown, min: number): v is number => Number.isInteger(v) && (v as number) >= min

function parseRect(raw: unknown, key: string): GridRect {
  if (!isObject(raw)) throw new DocumentError(`widget ${key} has no position`)
  const { x, y, w, h } = raw
  if (!isCount(x, 0) || !isCount(y, 0) || !isCount(w, 1) || !isCount(h, 1) || x + w > GRID_COLUMNS) {
    throw new DocumentError(`widget ${key} does not fit the ${GRID_COLUMNS}-column grid`)
  }
  if (y > MAX_ROW || h > MAX_HEIGHT) throw new DocumentError(`widget ${key} is too tall or too far down the grid`)
  return { x, y, w, h }
}

// parseDocument checks a document read from the server. Older schemas will be
// upgraded here; newer ones are refused so an old client never drops fields
// it does not understand.
export function parseDocument(raw: unknown, docSchema: number): DashboardDocument {
  if (docSchema !== DOC_SCHEMA) {
    throw new DocumentError(`this dashboard was saved by a newer version of Mapache (format ${docSchema})`)
  }
  if (!isObject(raw) || !Array.isArray(raw.widgets)) throw new DocumentError('the dashboard has no widget list')
  const keys = new Set<string>()
  const widgets = raw.widgets.map((w): WidgetPlacement => {
    if (!isObject(w) || typeof w.key !== 'string' || w.key === '') throw new DocumentError('a widget has no key')
    if (keys.has(w.key)) throw new DocumentError(`two widgets share the key ${w.key}`)
    keys.add(w.key)
    if (typeof w.use !== 'string' || !USE.test(w.use))
      throw new DocumentError(`widget ${w.key} names no widget version`)
    if (w.params !== undefined && !isObject(w.params)) throw new DocumentError(`widget ${w.key} has invalid settings`)
    return { key: w.key, use: w.use, params: w.params ?? {}, at: parseRect(w.at, w.key) }
  })
  return { widgets }
}

// The shareable file: the document plus what is needed to recognize it.
const FILE_FORMAT = 'mapache.dashboard'
const MAX_FILE_CHARS = 256 * 1024

export function toFile(title: string, document: DashboardDocument) {
  return JSON.stringify({ format: FILE_FORMAT, schema: DOC_SCHEMA, title, doc: document }, null, 2)
}

export function parseFile(text: string): { title: string; document: DashboardDocument } {
  if (text.length > MAX_FILE_CHARS) throw new DocumentError('the file is too large to be a dashboard')
  const file = parseJSON(text)
  if (!isObject(file) || file.format !== FILE_FORMAT) throw new DocumentError('this is not a Mapache dashboard file')
  const title =
    typeof file.title === 'string' && file.title.trim() ? file.title.trim().slice(0, 100) : 'Imported dashboard'
  return { title, document: parseDocument(file.doc, Number(file.schema)) }
}

export function parseJSON(text: string): unknown {
  try {
    return JSON.parse(text)
  } catch (e) {
    throw new DocumentError(`this is not valid JSON: ${(e as Error).message}`)
  }
}
