// What the response tree shows about the value that is picked: where it is in the body, the whole text of a long
// string, a string that holds JSON laid out, and a JWT read open. The tree clips a value to one line.
// Before: a long value ended in "…" and the only way to read it was to copy it out.
import { contains } from './fold'

/** The value at a path written the way childPath writes it ($.a.b[0]['x-id']); undefined when the path leads nowhere. */
export function valueAt(root: unknown, path: string): unknown {
  if (!path.startsWith('$')) return undefined
  let cur = root
  let i = 1
  while (i < path.length) {
    let key: string | number
    if (path[i] === '.') {
      const m = /^[A-Za-z_][A-Za-z0-9_]*/.exec(path.slice(i + 1))
      if (!m) return undefined
      key = m[0]
      i += 1 + m[0].length
    } else if (path.startsWith("['", i)) {
      let j = i + 2
      let name = ''
      while (j < path.length && !(path[j] === "'" && path[j + 1] === ']')) {
        if (path[j] === '\\' && path[j + 1] === "'") j++
        name += path[j++]
      }
      if (j >= path.length) return undefined
      key = name
      i = j + 2
    } else if (path[i] === '[') {
      const m = /^\[(\d+)\]/.exec(path.slice(i))
      if (!m) return undefined
      key = Number(m[1])
      i += m[0].length
    } else return undefined
    if (cur === null || typeof cur !== 'object') return undefined
    cur = (cur as Record<string | number, unknown>)[key]
  }
  return cur
}

export interface Jwt {
  header: unknown
  payload: unknown
}

function base64url(part: string): string | null {
  if (!/^[A-Za-z0-9_-]+$/.test(part)) return null
  try {
    const b = atob(part.replace(/-/g, '+').replace(/_/g, '/') + '='.repeat((4 - (part.length % 4)) % 4))
    return new TextDecoder('utf-8', { fatal: true }).decode(Uint8Array.from(b, (c) => c.charCodeAt(0)))
  } catch {
    return null
  }
}

/** A JWT read open (its header and payload; the signature is not checked), or null for any other text. */
export function decodeJwt(text: string): Jwt | null {
  const parts = text.trim().split('.')
  if (parts.length !== 3) return null
  const head = base64url(parts[0])
  const body = base64url(parts[1])
  if (head === null || body === null) return null
  try {
    const header = JSON.parse(head)
    const payload = JSON.parse(body)
    if (header === null || typeof header !== 'object' || payload === null || typeof payload !== 'object') return null
    return { header, payload }
  } catch {
    return null
  }
}

export interface ValueView {
  /** The whole value as text: a string as it is, anything else as indented JSON. */
  text: string
  /** A string that holds a JSON object or array, laid out; "" for any other. */
  pretty: string
  /** A JWT the string is, read open. */
  jwt: Jwt | null
  /** The text is long or has several lines, so the tree clips it. */
  long: boolean
}

/** Longest text the tree row shows before the panel is worth opening. */
export const ROW_TEXT = 80

export function describeValue(value: unknown): ValueView {
  const text = typeof value === 'string' ? value : (JSON.stringify(value, null, 2) ?? String(value))
  let pretty = ''
  let jwt: Jwt | null = null
  if (typeof value === 'string') {
    const t = value.trim()
    if (/^[{[]/.test(t)) {
      try {
        const parsed = JSON.parse(t)
        if (parsed !== null && typeof parsed === 'object') pretty = JSON.stringify(parsed, null, 2)
      } catch {
        // not JSON: shown as text
      }
    }
    jwt = decodeJwt(value)
  }
  return { text, pretty, jwt, long: text.length > ROW_TEXT || text.includes('\n') }
}

/**
 * The paths that stay in a search: what matches by its name or, for a leaf, its value, and everything that holds one.
 * Worked out once per search, so a row asks a set instead of every row scanning everything under it.
 * Before: each row scanned its whole subtree again, so a search over a big body took a second per key typed.
 */
export function visiblePaths(root: unknown, query: string, childOf: (parent: string, key: string | number) => string): Set<string> {
  const out = new Set<string>()
  if (!query) return out
  const walk = (value: unknown, key: string, path: string): boolean => {
    const container = value !== null && typeof value === 'object'
    let hit = contains(key, query) || (!container && contains(String(value), query))
    if (container) {
      const isArray = Array.isArray(value)
      for (const [k, v] of Object.entries(value as object)) if (walk(v, k, childOf(path, isArray ? Number(k) : k))) hit = true
    }
    if (hit) out.add(path)
    return hit
  }
  walk(root, '$', '$')
  return out
}
