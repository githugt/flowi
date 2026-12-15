// What the headers table shows: a filter, what changed since an earlier response, and Set-Cookie lines taken apart.
// Before: headers were a collapsed "N rows" block with no filter, and a Set-Cookie line was one long string.
import { contains } from '$lib/format/fold'
import type { MarkKind } from './diffmarks'
import type { Change } from './respdiff'

export interface HeaderRow {
  key: string
  value: string
}

export interface Cookie {
  name: string
  value: string
  /** Attributes in the order written: "Path=/", "HttpOnly". */
  attrs: string[]
}

/** A row, with what happened to it since the compared response. */
export type MarkedRow = HeaderRow & { mark?: { kind: MarkKind; was: string } }

/**
 * The rows with what changed (Go's header changes, which name each header in lower case). A header that is gone is put
 * at the end with the value it had. A name that is on several rows says what it was once.
 */
export function markHeaders(rows: HeaderRow[], changes: readonly Change[]): MarkedRow[] {
  const byName = new Map(changes.map((c) => [c.path, c]))
  const said = new Set<string>()
  const kept = rows.map((r): MarkedRow => {
    const c = byName.get(r.key.toLowerCase())
    if (!c) return r
    const was = said.has(c.path) ? '' : c.old
    said.add(c.path)
    return { ...r, mark: { kind: c.kind as MarkKind, was } }
  })
  const gone = changes.filter((c) => c.kind === 'removed').map((c): MarkedRow => ({ key: c.path, value: c.old, mark: { kind: 'removed', was: '' } }))
  return [...kept, ...gone]
}

/** The rows whose name or value contain the query, ignoring case and accents. An empty query keeps all of them. */
export function filterHeaders<T extends HeaderRow>(rows: T[], query: string): T[] {
  const q = query.trim()
  return q ? rows.filter((r) => contains(r.key, q) || contains(r.value, q)) : rows
}

/** Whether the row is a Set-Cookie header. */
export function isSetCookie(row: HeaderRow): boolean {
  return row.key.toLowerCase() === 'set-cookie'
}

/** A Set-Cookie value as a name, a value and its attributes. A value with no "=" has no cookie name: it is returned whole. */
export function parseSetCookie(value: string): Cookie {
  const [first, ...rest] = value.split(';').map((s) => s.trim())
  const eq = first.indexOf('=')
  const cookie = eq < 0 ? { name: '', value: first } : { name: first.slice(0, eq), value: first.slice(eq + 1) }
  return { ...cookie, attrs: rest.filter((a) => a !== '') }
}
