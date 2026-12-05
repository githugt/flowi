// Finds a field of a JSON text by its path, with no parsing of the whole text: the request body is what a person is
// typing, so it may be half written, hold {{templates}} where a value goes, or carry comments of the hand's own making.
// The scan reads only as far as it needs and gives up (null) on anything it cannot follow.
// Before: nothing mapped a server's "items[0].qty" to the line of the body that holds it, so the reader hunted for it.

export interface Located {
  /** 1-based line of the field's name (an object member) or of its value (an array element). */
  line: number
  /** Where the value starts and ends in the text. */
  from: number
  to: number
}

const isSpace = (c: string) => c === ' ' || c === '\t' || c === '\n' || c === '\r'

function skipSpace(t: string, i: number): number {
  while (i < t.length && isSpace(t[i])) i++
  return i
}

/** The end of the string that starts at i (a quote), or -1 when it never closes. */
function stringEnd(t: string, i: number): number {
  for (let j = i + 1; j < t.length; j++) {
    if (t[j] === '\\') j++
    else if (t[j] === '"') return j + 1
    else if (t[j] === '\n') return -1
  }
  return -1
}

/** The end of the value that starts at i: a string, a container, a {{template}} or a bare word such as 12 or true. -1 when it does not close. */
function valueEnd(t: string, i: number): number {
  const c = t[i]
  if (c === '"') return stringEnd(t, i)
  if (c === '{' || c === '[') return containerEnd(t, i)
  let j = i
  while (j < t.length && !/[\s,\]}]/.test(t[j])) {
    if (t.startsWith('{{', j)) {
      const close = t.indexOf('}}', j)
      if (close < 0) return -1
      j = close + 2
    } else j++
  }
  return j > i ? j : -1
}

function containerEnd(t: string, i: number): number {
  // A {{template}} in value position starts with { too: read it as the bare word it is.
  if (t.startsWith('{{', i)) {
    const close = t.indexOf('}}', i)
    return close < 0 ? -1 : close + 2
  }
  const open = t[i]
  const close = open === '{' ? '}' : ']'
  let j = skipSpace(t, i + 1)
  if (t[j] === close) return j + 1
  for (;;) {
    if (open === '{') {
      if (t[j] !== '"') return -1
      j = stringEnd(t, j)
      if (j < 0) return -1
      j = skipSpace(t, j)
      if (t[j] !== ':') return -1
      j = skipSpace(t, j + 1)
    }
    j = valueEnd(t, j)
    if (j < 0) return -1
    j = skipSpace(t, j)
    if (t[j] === ',') j = skipSpace(t, j + 1)
    else return t[j] === close ? j + 1 : -1
  }
}

interface Child {
  keyAt: number
  from: number
  to: number
}

/** The member of the object, or the element of the array, that starts at i and is called seg (a key, or an index as digits). */
function childOf(t: string, i: number, seg: string): Child | null {
  const open = t[i]
  if (open !== '{' && open !== '[') return null
  const close = open === '{' ? '}' : ']'
  let j = skipSpace(t, i + 1)
  let index = 0
  while (j < t.length && t[j] !== close) {
    const keyAt = j
    let name = ''
    if (open === '{') {
      if (t[j] !== '"') return null
      const end = stringEnd(t, j)
      if (end < 0) return null
      try {
        name = JSON.parse(t.slice(j, end)) as string
      } catch {
        return null
      }
      j = skipSpace(t, end)
      if (t[j] !== ':') return null
      j = skipSpace(t, j + 1)
    } else name = String(index)
    const end = valueEnd(t, j)
    if (end < 0) return null
    if (name === seg) return { keyAt: open === '{' ? keyAt : j, from: j, to: end }
    j = skipSpace(t, end)
    if (t[j] === ',') j = skipSpace(t, j + 1)
    else if (t[j] !== close) return null
    index++
  }
  return null
}

/** The field at path (keys, and indexes as digits) in a JSON text, or null when the text is not followed that far. */
export function locateJsonPath(text: string, path: string[]): Located | null {
  const start = skipSpace(text, 0)
  if (!path.length || (text[start] !== '{' && text[start] !== '[')) return null
  let found: Child = { keyAt: start, from: start, to: start }
  for (const seg of path) {
    const next = childOf(text, found.from, seg)
    if (!next) return null
    found = next
  }
  let line = 1
  for (let i = 0; i < found.keyAt; i++) if (text[i] === '\n') line++
  return { line, from: found.from, to: found.to }
}

const NUMBER = /^-?(0|[1-9]\d*)(\.\d+)?([eE][+-]?\d+)?$/

/** The number written at path, when the value there is a plain number literal (not a {{template}}, not a string). */
export function numberLiteralAt(text: string, path: string[]): Located | null {
  const at = locateJsonPath(text, path)
  return at && NUMBER.test(text.slice(at.from, at.to)) ? at : null
}

/** The text with the number at path replaced by value; null when the value there is not a plain number or value is not a number. */
export function replaceNumberAt(text: string, path: string[], value: string): string | null {
  if (!NUMBER.test(value)) return null
  const at = numberLiteralAt(text, path)
  return at ? text.slice(0, at.from) + value + text.slice(at.to) : null
}
