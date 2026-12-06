// Fields the ambient comparison leaves out: the ones that change on every send (an id, a timestamp), so the marks that
// are left mean something. A field is ignored by pattern: a place in the body with every list position written [*],
// so ignoring $.items[0].id ignores the id of every item, not only the first.
// Before: a field that always changed would have been marked on every send, and people learn to stop looking at marks.
import { childPath } from './jsonpath'

/** Any position of a list in a pattern. */
const ANY = Symbol('any index')
export type Step = string | number | typeof ANY

/** The most patterns kept for one request: a list longer than that is a body that should be compared another way. */
export const MAX_IGNORED = 50

/** The steps of a path written the way childPath writes it ($.a['x-id'][0]), or of a pattern ($.a[*]); null for anything else. */
export function parseSteps(path: string, pattern = false): Step[] | null {
  if (!path.startsWith('$')) return null
  const out: Step[] = []
  let i = 1
  while (i < path.length) {
    if (path[i] === '.') {
      const m = /^[A-Za-z_][A-Za-z0-9_]*/.exec(path.slice(i + 1))
      if (!m) return null
      out.push(m[0])
      i += 1 + m[0].length
    } else if (path.startsWith("['", i)) {
      let j = i + 2
      let name = ''
      while (j < path.length && !(path[j] === "'" && path[j + 1] === ']')) {
        if (path[j] === '\\' && path[j + 1] === "'") j++
        name += path[j++]
      }
      if (j >= path.length) return null
      out.push(name)
      i = j + 2
    } else if (pattern && path.startsWith('[*]', i)) {
      out.push(ANY)
      i += 3
    } else {
      const m = /^\[(\d+)\]/.exec(path.slice(i))
      if (!m) return null
      out.push(Number(m[1]))
      i += m[0].length
    }
  }
  return out
}

/**
 * The paths respdiff writes for a JSON body ($.items[3].price, $["x id"]) as the tree writes them, so a change can be
 * found on its row. Null for a path that is not one of a JSON body ("line 12", a header's name).
 * Before: respdiff quotes a key with ["…"] and allows - and a leading digit in a plain name; the tree uses ['…'] and
 * only letters, digits and _, so the same key had two spellings.
 */
export function treePathOf(diffPath: string): string | null {
  const steps = parseDiffPath(diffPath)
  return steps ? fromSteps(steps) : null
}

/** A path from its steps, written the way childPath writes it. */
export function fromSteps(steps: readonly (string | number)[]): string {
  return steps.reduce<string>((p, s) => childPath(p, s), '$')
}

/** The steps of one of respdiff's body paths: $.a.b, $.a[3], $.a["any key"]. */
export function parseDiffPath(path: string): (string | number)[] | null {
  if (path !== '$' && !path.startsWith('$.') && !path.startsWith('$[')) return null
  const out: (string | number)[] = []
  let i = 1
  while (i < path.length) {
    if (path[i] === '.') {
      let j = i + 1
      while (j < path.length && path[j] !== '.' && path[j] !== '[') j++
      if (j === i + 1) return null
      out.push(path.slice(i + 1, j))
      i = j
    } else if (path[i] === '[' && path[i + 1] === '"') {
      let j = i + 2
      while (j < path.length && path[j] !== '"') j += path[j] === '\\' ? 2 : 1
      if (path[j + 1] !== ']') return null
      try {
        out.push(JSON.parse(path.slice(i + 1, j + 1)) as string)
      } catch {
        return null
      }
      i = j + 2
    } else if (path[i] === '[') {
      const j = path.indexOf(']', i)
      const n = j < 0 ? '' : path.slice(i + 1, j)
      if (!/^\d+$/.test(n)) return null
      out.push(Number(n))
      i = j + 1
    } else {
      return null
    }
  }
  return out
}

/** The pattern that ignores a field: its path with every list position as [*]; null for a path that is not one of the body. */
export function ignorePattern(path: string): string | null {
  const steps = parseSteps(path)
  if (!steps) return null
  return steps.reduce<string>((p, s) => (typeof s === 'number' ? `${p}[*]` : childPath(p, s as string)), '$')
}

/** Whether a pattern covers a path. */
export function patternMatches(pattern: string, path: string): boolean {
  const want = parseSteps(pattern, true)
  const have = parseSteps(path)
  if (!want || !have || want.length !== have.length) return false
  return want.every((w, i) => (w === ANY ? typeof have[i] === 'number' : w === have[i]))
}

/** Whether any of the patterns covers the path. */
export function isIgnored(path: string, patterns: readonly string[]): boolean {
  return patterns.some((p) => patternMatches(p, path))
}

/** The patterns after one more is added: no duplicate, no more than MAX_IGNORED. */
export function withPattern(patterns: readonly string[], pattern: string): string[] {
  if (patterns.includes(pattern)) return [...patterns]
  return [...patterns, pattern].slice(-MAX_IGNORED)
}

/** The patterns after one is taken out. */
export function withoutPattern(patterns: readonly string[], pattern: string): string[] {
  return patterns.filter((p) => p !== pattern)
}

/** What the browser's storage held: request id → patterns. Anything that is not that is dropped, never thrown. */
export function parseIgnored(raw: string | null): Record<string, string[]> {
  if (!raw) return {}
  try {
    const v: unknown = JSON.parse(raw)
    if (v === null || typeof v !== 'object' || Array.isArray(v)) return {}
    const out: Record<string, string[]> = {}
    for (const [node, list] of Object.entries(v)) {
      if (!Array.isArray(list)) continue
      const keep = list.filter((p): p is string => typeof p === 'string' && parseSteps(p, true) !== null).slice(0, MAX_IGNORED)
      if (keep.length) out[node] = keep
    }
    return out
  } catch {
    return {}
  }
}
