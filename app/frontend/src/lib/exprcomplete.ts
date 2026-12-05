export interface Item {
  insert: string
  detail: string
  /** What picking it writes when that is more than `insert`: a function with arguments, "$int(min, max)". */
  apply?: string
}

/**
 * What picking a suggestion writes in place of the typed part, and what is selected afterwards, as offsets from where
 * the typed part began. A template (not `bare`) is closed with }} unless the text after the caret already closes it;
 * a function written with arguments has them selected, so typing replaces them; anything else leaves the caret after
 * the braces. Before: picking `env.base_url` left "{{env.base_url" open, and `$int` left the person to remember what
 * it takes.
 */
export function pickOf(item: Item, rest: string, bare: boolean): { text: string; select: [number, number] } {
  const written = item.apply || item.insert
  // A namespace ("vars.") is the start of a longer word: leave the braces open and the caret after the dot, so the
  // names inside it are offered next. Before: it was closed as "{{vars.}}" with the caret outside.
  const prefix = written.endsWith('.')
  const closing = bare || prefix || rest.startsWith('}}') ? '' : '}}'
  const open = written.indexOf('(')
  const close = written.lastIndexOf(')')
  if (!bare && item.apply && open >= 0 && close > open) return { text: written + closing, select: [open + 1, close] }
  const caret = written.length + (bare || prefix ? 0 : 2)
  return { text: written + closing, select: [caret, caret] }
}

export interface Suggestion {
  from: number
  to: number
  items: Item[]
}

// A word being typed: a name, then dotted members and [0] positions (body.items[0].id). The word
// must not follow a dot or a bracket, which would make it the middle of a longer one.
const word = /(?<![A-Za-z0-9_.\]])[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]*|\[\d+\])*$/

/** Whether the caret is inside a quoted text, where names are not read. */
function inText(before: string): boolean {
  let quote = ''
  for (const ch of before) {
    if (quote) quote = ch === quote ? '' : quote
    else if (ch === '"' || ch === "'") quote = ch
  }
  return quote !== ''
}

/** How a list of suggestions is cut. */
export interface SuggestOptions {
  /** The most suggestions listed; Infinity lists every one. */
  limit: number
  /**
   * Also complete a word typed inside an open {{ … }}, even within a quoted text. For a field with no template
   * completion of its own (a check): there {{name}} is read as an expression, so the same names apply. A field that
   * has one leaves what is between braces to it.
   */
  braces: boolean
}

/** What a field lists as it is typed in. One shared object: it is frozen, so every field can use it as it is. */
export const DEFAULT_SUGGEST: Readonly<SuggestOptions> = Object.freeze({ limit: 12, braces: false })

/** What a check lists: the default, and the words between braces too. */
export const CHECK_SUGGEST: Readonly<SuggestOptions> = Object.freeze({ limit: 12, braces: true })

/** Every suggestion, for a test of what is offered, so a limit cannot hide a name that is missing. */
export const UNBOUNDED_SUGGEST: Readonly<SuggestOptions> = Object.freeze({ limit: Infinity, braces: false })

/**
 * What can complete the word before the caret: the vocabulary entries that start with it. Nothing
 * when the caret is in a quoted text, inside an open {{ (the template completion owns that), or
 * after a space, and nothing for a word that is already complete.
 */
export function suggestFor(text: string, caret: number, vocabulary: Item[], options: Readonly<SuggestOptions> = DEFAULT_SUGGEST): Suggestion | null {
  const before = text.slice(0, caret)
  const open = before.lastIndexOf('{{')
  const inBraces = open >= 0 && !before.slice(open).includes('}}')
  // Between braces the template completion owns the word, unless the field has none: then the quotes that matter are
  // the ones after the braces ("{{exa" is a word inside a text, but {{ x == "a" is a word inside a quote).
  if (inBraces ? !options.braces || inText(before.slice(open + 2)) : inText(before)) return null
  const m = word.exec(before)
  if (!m) return null
  const typed = m[0].toLowerCase()
  const items = vocabulary.filter((v) => v.insert.toLowerCase().startsWith(typed) && v.insert.toLowerCase() !== typed).slice(0, options.limit)
  return items.length ? { from: m.index, to: caret, items } : null
}

/** Whether the caret is inside an unclosed {{ ... }}. */
export function inTemplate(text: string, caret: number): boolean {
  const before = text.slice(0, caret)
  const open = before.lastIndexOf('{{')
  return open >= 0 && !before.slice(open).includes('}}')
}

const plain = /^[A-Za-z_][A-Za-z0-9_]*$/

/** How far into a body its paths are listed. */
export interface PathOptions {
  /** How many levels down: body.user.name is two. */
  depth: number
  /** The most paths listed. */
  maxPaths: number
}

/** What a check lists of a response body. Shared and frozen, like DEFAULT_SUGGEST. */
export const DEFAULT_PATHS: Readonly<PathOptions> = Object.freeze({ depth: 4, maxPaths: 200 })

/**
 * The paths into a parsed body, as an expression writes them: body.user.name, body.items[0].id.
 * A list is offered by its first item, which is how its shape is known. Keys that are not plain
 * words are left out: they are written with ["…"].
 */
export function bodyPaths(value: unknown, prefix: string, detail: string, options: Readonly<PathOptions> = DEFAULT_PATHS): Item[] {
  const out: Item[] = []
  const walk = (v: unknown, path: string, left: number) => {
    if (out.length >= options.maxPaths || left === 0 || v === null || typeof v !== 'object') return
    if (Array.isArray(v)) {
      if (v.length === 0) return
      out.push({ insert: `${path}[0]`, detail })
      walk(v[0], `${path}[0]`, left - 1)
      return
    }
    for (const [k, child] of Object.entries(v)) {
      // Before: the cap was checked only when a level was entered, so one wide object listed all its keys.
      if (out.length >= options.maxPaths) return
      if (!plain.test(k)) continue
      out.push({ insert: `${path}.${k}`, detail })
      walk(child, `${path}.${k}`, left - 1)
    }
  }
  out.push({ insert: prefix, detail })
  walk(value, prefix, options.depth)
  return out
}
