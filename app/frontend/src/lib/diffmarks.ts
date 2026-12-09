// What the response tree marks as changed since the last good response ("Send, then see what changed"). It reads the
// comparison the Go side already makes (RequestService.CompareWith, the one behind "Compare with previous"): this file
// turns its list of changes into marks the tree can look up by row, leaving out the fields the person ignored.
// Before: the comparison was a separate list, asked for from a menu, that nobody opened after a send.
import { fromSteps, isIgnored, parseDiffPath, treePathOf } from './ignorepaths'
import type { ResponseDiff } from './respdiff'

export type MarkKind = 'changed' | 'added' | 'removed'

/** What happened to one value: what it was, and what it is now ('' for the side that is not there). */
export interface FieldMark {
  kind: MarkKind
  was: string
  now: string
}

/** A value that was in the last good response and is not in this one: it is drawn in place, struck through. */
export interface GoneField {
  key: string | number
  path: string
  mark: FieldMark
}

export interface DiffMarks {
  /** When the response they are compared with came, "14:02:11". */
  since: string
  /** Changed and added values, by the path the tree gives the row. */
  marks: Map<string, FieldMark>
  /** Removed values, by the path of what held them. */
  gone: Map<string, GoneField[]>
  /** How many marks are inside each branch (the branch itself is not counted): a folded branch says it holds some. */
  below: Map<string, number>
  changed: number
  added: number
  removed: number
  /** changed + added + removed: what the header says. */
  total: number
  /** Changes found beyond the limit Go lists. */
  more: number
  /** Changes left out because the field is ignored. */
  ignored: number
  /** Headers that differ: they have no row in the body, and are marked in the headers table. */
  headers: number
}

const KIND: Record<string, MarkKind> = { added: 'added', removed: 'removed' }

/**
 * The marks of a comparison, or null when the body is not compared by path (text, binary, no body): there is no row to
 * put a mark on. `ignore` are the patterns of fields to leave out (lib/ignorepaths).
 */
export function buildMarks(diff: ResponseDiff, since: string, ignore: readonly string[] = []): DiffMarks | null {
  if (diff.bodyMode !== 'json') return null
  const out: DiffMarks = {
    since,
    marks: new Map(),
    gone: new Map(),
    below: new Map(),
    changed: 0,
    added: 0,
    removed: 0,
    total: 0,
    more: diff.truncated,
    ignored: 0,
    headers: diff.headers.length,
  }
  const inside = (steps: readonly (string | number)[]) => {
    for (let n = 0; n < steps.length; n++) {
      const up = fromSteps(steps.slice(0, n))
      out.below.set(up, (out.below.get(up) ?? 0) + 1)
    }
  }
  for (const c of diff.body) {
    const steps = parseDiffPath(c.path)
    const path = treePathOf(c.path)
    if (!steps || !path) continue
    if (isIgnored(path, ignore)) {
      out.ignored++
      continue
    }
    const mark: FieldMark = { kind: KIND[c.kind] ?? 'changed', was: c.old, now: c.new }
    if (mark.kind === 'removed' && steps.length > 0) {
      const parent = fromSteps(steps.slice(0, -1))
      out.gone.set(parent, [...(out.gone.get(parent) ?? []), { key: steps[steps.length - 1], path, mark }])
      out.removed++
    } else {
      out.marks.set(path, mark)
      if (mark.kind === 'added') out.added++
      else out.changed++
    }
    inside(steps)
  }
  out.total = out.changed + out.added + out.removed
  return out
}

/** The paths that stay in the "only changes" view: every mark, what holds it, and the place a gone value was. */
export function changedPaths(m: DiffMarks): Set<string> {
  return new Set([...m.marks.keys(), ...m.below.keys()])
}

/** Whether neither the body nor a compared header differs. */
export function isSame(m: DiffMarks): boolean {
  return !m.total && !m.more && !m.headers
}

/**
 * The words of the header chip: "~ 3 changes since 14:02:11", "~ 1 header changed since 14:02:11", or that nothing
 * differs. When Go found more changes than it lists (200), the marks are the first ones only, so the chip says "200+"
 * and not a count that is neither the marks nor the whole.
 * Before: it added the unlisted count to the marked ones and put a + after the sum, a number nobody could find on screen;
 * and a response that differed only in its headers said "Same as".
 */
export function changeSummary(m: DiffMarks): string {
  if (isSame(m)) return `Same as ${m.since}`
  const headers = `${m.headers} ${m.headers === 1 ? 'header' : 'headers'}`
  if (!m.total && !m.more) return `~ ${headers} changed since ${m.since}`
  const count = !m.total ? 'more' : m.more ? `${m.total}+` : `${m.total}`
  const noun = m.total === 1 && !m.more ? 'change' : 'changes'
  const body = m.headers ? `${count} body ${noun}, ${headers}` : `${count} ${noun}`
  return `~ ${body} since ${m.since}`
}

/** The same in a narrow pane: one number for the body and the headers together. */
export function shortSummary(m: DiffMarks): string {
  if (isSame(m)) return 'Same'
  if (!m.total && m.more) return '~ more'
  return `~ ${m.total + m.headers}${m.more ? '+' : ''}`
}

/** What the chip's tooltip adds when there are more changes than marks: how many are not marked. */
export function moreNote(m: DiffMarks): string {
  return m.more ? `${m.more} more ${m.more === 1 ? 'change is' : 'changes are'} not marked: only the first ${m.total + m.ignored} are listed.` : ''
}

/** Short words for each kind, for a screen reader (the mark in the margin is only a symbol). */
export const markWords: Record<MarkKind, string> = { changed: 'changed', added: 'new', removed: 'gone' }

/** The symbol in the margin: ~ changed, + new, − gone (the same as the comparison panel's). */
export const markSymbol: Record<MarkKind, string> = { changed: '~', added: '+', removed: '−' }

/**
 * How many lines a value takes in the tree, a branch and all that is in it: what "… 12 unchanged lines" counts. A body
 * of a million rows is counted to `cap` and no further, so folding it costs nothing noticeable.
 */
export function lineCount(value: unknown, cap = 100_000): number {
  let n = 0
  const walk = (v: unknown) => {
    if (n >= cap) return
    n++
    if (v !== null && typeof v === 'object') for (const c of Object.values(v)) walk(c)
  }
  walk(value)
  return n
}

/** The fold's words: "… 12 unchanged lines", with a + when the count was cut at the cap. */
export function foldText(lines: number, cap = 100_000): string {
  return `… ${lines >= cap ? `${cap}+` : lines} unchanged ${lines === 1 ? 'line' : 'lines'}`
}
