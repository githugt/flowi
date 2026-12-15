import { MATCH_LIMIT } from './jsonpath'

/** A found piece of a text: the characters from, up to but not including to. */
export interface Found {
  from: number
  to: number
}

/**
 * Where query is in text, ignoring case, in order and not overlapping, at most MATCH_LIMIT. The search of the Pretty,
 * Text and Raw views of a body, which are text: the tree searches names and values instead (jsonpath.ts).
 * Before: a search over the pretty text only worked by switching to the tree, and Text and Raw had none.
 */
export function findText(text: string, query: string): Found[] {
  if (!query || !text) return []
  const out: Found[] = []
  const re = new RegExp(query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'gi')
  for (const m of text.matchAll(re)) {
    out.push({ from: m.index, to: m.index + m[0].length })
    if (out.length >= MATCH_LIMIT) break
  }
  return out
}

/** A piece of a text, and whether it is a match and the one the search is at. */
export interface Piece {
  text: string
  hit: boolean
  current: boolean
}

/** The text cut at the matches, in order, so a view can draw the matches apart. */
export function cutAt(text: string, found: readonly Found[], current: number): Piece[] {
  const out: Piece[] = []
  let at = 0
  found.forEach((f, i) => {
    if (f.from > at) out.push({ text: text.slice(at, f.from), hit: false, current: false })
    out.push({ text: text.slice(f.from, f.to), hit: true, current: i === current })
    at = f.to
  })
  if (at < text.length) out.push({ text: text.slice(at), hit: false, current: false })
  return out
}
