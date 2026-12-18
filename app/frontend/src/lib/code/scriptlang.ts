// JavaScript and Python for the code panel: the snippets Flowi writes (fetch, requests) as small stream tokenizers, so the window
// needs no language package for them. Keywords, strings, object keys and keyword arguments, numbers, comments and punctuation get
// their own colours; they do not check anything.
import { StreamLanguage, type StringStream } from '@codemirror/language'
import { tags } from '@lezer/highlight'

interface State {
  inBlockComment: boolean
}

const tokenTable = {
  keyword: tags.keyword,
  atom: tags.atom,
  string: tags.string,
  key: tags.propertyName,
  number: tags.number,
  comment: tags.comment,
  punct: tags.punctuation,
}

// Reads a string up to its closing quote (a backslash escapes the next character); one not closed runs to the end of the line.
function quoted(stream: StringStream, quote: string): void {
  stream.next()
  while (!stream.eol()) {
    const c = stream.next()
    if (c === '\\') stream.next()
    else if (c === quote) return
  }
}

const NUMBER = /^\d[\d_]*(\.\d+)?([eE][+-]?\d+)?/

const jsKeywords = new Set(
  'const let var function return if else for while do switch case break continue new delete typeof instanceof in of await async import export from default class extends try catch finally throw this void yield'.split(' '),
)
const jsAtoms = new Set(['true', 'false', 'null', 'undefined', 'NaN', 'Infinity'])

function jsToken(stream: StringStream, state: State): string | null {
  if (state.inBlockComment) {
    if (stream.skipTo('*/')) {
      stream.match('*/')
      state.inBlockComment = false
    } else stream.skipToEnd()
    return 'comment'
  }
  if (stream.eatSpace()) return null
  if (stream.match('//')) {
    stream.skipToEnd()
    return 'comment'
  }
  if (stream.match('/*')) {
    state.inBlockComment = true
    return jsToken(stream, state) ?? 'comment'
  }
  const c = stream.peek()
  if (c === '"' || c === "'" || c === '`') {
    quoted(stream, c)
    return stream.match(/^\s*:/, false) ? 'key' : 'string'
  }
  if (stream.match(NUMBER)) return 'number'
  if (stream.match(/^[A-Za-z_$][\w$]*/)) {
    const word = stream.current()
    if (jsKeywords.has(word)) return 'keyword'
    if (jsAtoms.has(word)) return 'atom'
    return stream.match(/^\s*:(?!:)/, false) ? 'key' : null
  }
  stream.next()
  return '{}[]().,:;=>'.includes(c ?? '') ? 'punct' : null
}

export const javascriptLanguage = StreamLanguage.define<State>({
  name: 'javascript',
  startState: () => ({ inBlockComment: false }),
  copyState: (s) => ({ ...s }),
  token: jsToken,
  tokenTable,
})

const pyKeywords = new Set(
  'import from as def return if elif else for while in with and or not is lambda class try except finally raise pass break continue async await del global yield'.split(' '),
)
const pyAtoms = new Set(['True', 'False', 'None'])

// `depth` counts the open brackets: `name=` is a keyword argument inside a call, and an assignment outside one.
function pyToken(stream: StringStream, state: { depth: number }): string | null {
  if (stream.eatSpace()) return null
  if (stream.match('#')) {
    stream.skipToEnd()
    return 'comment'
  }
  const c = stream.peek()
  if (c === '"' || c === "'") {
    quoted(stream, c)
    return stream.match(/^\s*:/, false) ? 'key' : 'string'
  }
  if (stream.match(NUMBER)) return 'number'
  if (stream.match(/^[A-Za-z_][\w]*/)) {
    const word = stream.current()
    if (pyKeywords.has(word)) return 'keyword'
    if (pyAtoms.has(word)) return 'atom'
    return state.depth > 0 && stream.match(/^\s*=(?!=)/, false) ? 'key' : null // headers=…, data=…: a keyword argument
  }
  stream.next()
  if (c === '(' || c === '[' || c === '{') state.depth++
  else if (c === ')' || c === ']' || c === '}') state.depth = Math.max(0, state.depth - 1)
  return '{}[]().,:;='.includes(c ?? '') ? 'punct' : null
}

export const pythonLanguage = StreamLanguage.define<{ depth: number }>({
  name: 'python',
  startState: () => ({ depth: 0 }),
  copyState: (s) => ({ ...s }),
  token: pyToken,
  tokenTable,
})
