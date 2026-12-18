// Syntax colouring shared by the code editor and the read-only code views. Both mark text with
// @lezer/highlight's classHighlighter classes (tok-string, tok-number, …), which app.css colours from
// theme tokens, and mark {{templates}} with tok-template.
import { highlightTree, classHighlighter } from '@lezer/highlight'
import { jsonLanguage } from '@codemirror/lang-json'
import { yamlLanguage } from '@codemirror/lang-yaml'
import { xmlLanguage } from './xmllang'
import { sqlLanguage } from './sqllang'
import { graphqlLanguage } from './graphqllang'
import { javascriptLanguage, pythonLanguage } from './scriptlang'

/**
 * curl and shell are command lines (curl was the first), powershell a PowerShell one, http a .http file's request: the small
 * readers below colour them. javascript and python are the snippets Flowi writes (fetch, requests).
 */
export type CodeLang = 'json' | 'yaml' | 'xml' | 'sql' | 'graphql' | 'text' | 'curl' | 'shell' | 'powershell' | 'http' | 'javascript' | 'python'

export interface Segment {
  text: string
  cls: string
}

/** Templates are coloured in any language: they are Flowi's own, inside JSON strings as much as in text. */
export const templatePattern = /\{\{[^{}]*\}\}/g

/** The language of text shown without one: JSON or XML when it starts like them, else plain text. */
export function guessLang(text: string): CodeLang {
  const start = text.trimStart()[0]
  if (start === '{' || start === '[') return 'json'
  return start === '<' ? 'xml' : 'text'
}

const parsers = { json: jsonLanguage.parser, yaml: yamlLanguage.parser, xml: xmlLanguage.parser, sql: sqlLanguage.parser, graphql: graphqlLanguage.parser, javascript: javascriptLanguage.parser, python: pythonLanguage.parser }

type Mark = (from: number, to: number, cls: string) => void

/** Colours text[from, to) as JSON, the way the body editor does. */
function markJson(text: string, from: number, to: number, mark: Mark) {
  const part = text.slice(from, to)
  highlightTree(parsers.json.parse(part), classHighlighter, (a, b, cls) => mark(from + a, from + b, cls))
}

const headerFlags = new Set(['-H', '--header'])
const SQL_START = /^\s*(select|with|insert|update|delete|show|explain|describe|values|create|pragma)\b/i

/** One piece of a shell word: words are made of pieces, as in `'it'\''s'` (a quoted piece, an escaped quote, a quoted piece). */
interface Piece {
  kind: 'raw' | 'esc' | 'single' | 'double' | 'subst'
  from: number
  to: number
}

interface Tok {
  type: 'word' | 'op' | 'cont' | 'comment'
  from: number
  to: number
  pieces?: Piece[]
  op?: string
}

const isSpace = (c: string | undefined) => c === ' ' || c === '\t' || c === '\n' || c === '\r'

/**
 * Cuts text[from, to) into the words, operators and line continuations of a shell command line (or, with `ps`, a PowerShell
 * one: a backtick continues the line, `''` is a quote inside '…', and `@{ 'k' = 'v' }` has its own marks).
 */
function shellTokens(text: string, from: number, to: number, ps: boolean): Tok[] {
  const toks: Tok[] = []
  const cont = ps ? '`' : '\\'
  const operatorAt = (i: number): string => {
    const c = text[i]
    if (ps) return c === '@' && text[i + 1] === '{' ? '@{' : '|;{}=()'.includes(c) ? c : ''
    return c === '|' ? (text[i + 1] === '|' ? '||' : '|') : c === ';' ? ';' : c === '&' && text[i + 1] === '&' ? '&&' : ''
  }
  let i = from
  while (i < to) {
    const c = text[i]
    if (isSpace(c)) {
      i++
      continue
    }
    if (c === cont && (text[i + 1] === '\n' || (text[i + 1] === '\r' && text[i + 2] === '\n'))) {
      toks.push({ type: 'cont', from: i, to: i + 1 })
      i += text[i + 1] === '\n' ? 2 : 3
      continue
    }
    if (c === '#') {
      const end = text.indexOf('\n', i)
      const stop = end < 0 || end > to ? to : end
      toks.push({ type: 'comment', from: i, to: stop })
      i = stop
      continue
    }
    const op = operatorAt(i)
    if (op) {
      toks.push({ type: 'op', from: i, to: i + op.length, op })
      i += op.length
      continue
    }
    const pieces: Piece[] = []
    let j = i
    while (j < to && !isSpace(text[j]) && !operatorAt(j)) {
      const d = text[j]
      let e = j + 1
      if (d === "'") {
        // In PowerShell a doubled quote stays in the string.
        while (e < to && !(text[e] === "'" && !(ps && text[e + 1] === "'"))) e += ps && text[e] === "'" ? 2 : 1
        pieces.push({ kind: 'single', from: j, to: Math.min(to, e + 1) })
        e = Math.min(to, e + 1)
      } else if (d === '"') {
        while (e < to && text[e] !== '"') e += text[e] === cont ? 2 : 1
        e = Math.min(to, e + 1)
        pieces.push({ kind: 'double', from: j, to: e })
      } else if (!ps && d === '\\' && j + 1 < to) {
        e = j + 2
        pieces.push({ kind: 'esc', from: j, to: e })
      } else if (!ps && d === '$' && text[j + 1] === '(') {
        let depth = 1
        e = j + 2
        while (e < to && depth > 0) {
          if (text[e] === '(') depth++
          else if (text[e] === ')') depth--
          e++
        }
        pieces.push({ kind: 'subst', from: j, to: e })
      } else {
        while (e < to && !isSpace(text[e]) && !operatorAt(e) && text[e] !== "'" && text[e] !== '"' && !(!ps && (text[e] === '\\' || (text[e] === '$' && text[e + 1] === '(')))) e++
        pieces.push({ kind: 'raw', from: j, to: e })
      }
      j = e
    }
    toks.push({ type: 'word', from: i, to: j, pieces })
    i = j
  }
  return toks
}

/** The inside of a quoted piece, without its quotes (a quote left open runs to the end). */
function innerOf(text: string, p: Piece): [number, number] {
  const q = text[p.from]
  const closed = p.to - p.from >= 2 && text[p.to - 1] === q
  return [p.from + 1, closed ? p.to - 1 : p.to]
}

function markSql(text: string, from: number, to: number, mark: Mark) {
  highlightTree(parsers.sql.parse(text.slice(from, to)), classHighlighter, (a, b, cls) => mark(from + a, from + b, cls))
}

/**
 * A command line of a shell, or of PowerShell: the command and its subcommands as keywords, flags (and their values) in the
 * colour curl's flags always had, strings, a JSON body or a SQL statement inside a quoted argument in its own colours,
 * header names, and the commands inside `$( … )`. It colours whatever tool the snippet is for: curl, wget, xh, grpcurl, psql, aws …
 */
function markShell(text: string, from: number, to: number, ps: boolean, mark: Mark) {
  const toks = shellTokens(text, from, to, ps)
  let command = true // the next word is a command
  let commandName = ''
  let flag = ''

  const quotedValue = (p: Piece, asHeader: boolean) => {
    const [a, b] = innerOf(text, p)
    const body = text.slice(a, b)
    if (asHeader) {
      mark(p.from, a, 'tok-punctuation')
      markHeader(text, a, b, mark)
      mark(b, p.to, 'tok-punctuation')
    } else if (/^\s*[{[]/.test(body)) {
      mark(p.from, a, 'tok-punctuation')
      markJson(text, a, b, mark)
      mark(b, p.to, 'tok-punctuation')
    } else if (SQL_START.test(body)) {
      mark(p.from, a, 'tok-punctuation')
      markSql(text, a, b, mark)
      mark(b, p.to, 'tok-punctuation')
    } else {
      mark(p.from, p.to, 'tok-string')
    }
  }

  // Pieces that are not one plain quoted string (`'it'\''s'`, "$(…)"): each in its own way.
  const mixed = (pieces: Piece[], sql: boolean) => {
    for (const p of pieces) {
      if (p.kind === 'esc') mark(p.from, p.to, 'tok-punctuation')
      else if (p.kind === 'subst') {
        mark(p.from, p.from + 2, 'tok-punctuation')
        markShell(text, p.from + 2, text[p.to - 1] === ')' ? p.to - 1 : p.to, ps, mark)
        if (text[p.to - 1] === ')') mark(p.to - 1, p.to, 'tok-punctuation')
      } else if (p.kind === 'double') {
        // A string, with the commands inside it.
        let at = p.from
        for (const m of text.slice(p.from, p.to).matchAll(/\$\(/g)) {
          const s = p.from + m.index
          let depth = 1
          let e = s + 2
          while (e < p.to && depth > 0) {
            if (text[e] === '(') depth++
            else if (text[e] === ')') depth--
            e++
          }
          mark(at, s, 'tok-string')
          mixed([{ kind: 'subst', from: s, to: e }], false)
          at = e
        }
        mark(at, p.to, 'tok-string')
      } else if (p.kind === 'single' && sql) {
        const [a, b] = innerOf(text, p)
        mark(p.from, a, 'tok-punctuation')
        markSql(text, a, b, mark)
        mark(b, p.to, 'tok-punctuation')
      } else mark(p.from, p.to, 'tok-string')
    }
  }

  const value = (pieces: Piece[], forFlag: string, isKey: boolean) => {
    const start = pieces[0].from
    const end = pieces[pieces.length - 1].to
    if (command) {
      mark(start, end, 'tok-keyword')
      commandName = text.slice(start, end).toLowerCase()
      command = false
      return
    }
    // A header is the value of -H / --header, or (for the tools that take them bare) a 'Name:value' argument.
    const quote = pieces.find((p) => p.kind === 'single' || p.kind === 'double')
    const bare = (commandName === 'xh' || commandName === 'http') && !forFlag && quote === pieces[0] && /^\s*[A-Za-z][\w-]*:(?!\/)/.test(text.slice(...innerOf(text, pieces[0])))
    const asHeader = headerFlags.has(forFlag) || bare
    const only = pieces.length === 1 ? pieces[0] : undefined
    if (only && (only.kind === 'single' || only.kind === 'double') && !(only.kind === 'double' && text.slice(only.from, only.to).includes('$('))) {
      if (isKey) mark(only.from, only.to, 'tok-propertyName')
      else quotedValue(only, asHeader)
      return
    }
    if (asHeader) {
      const first = pieces[0]
      const [a] = innerOf(text, first)
      const colon = text.indexOf(':', a)
      if (colon >= 0 && colon < end) {
        mark(first.from, a, 'tok-punctuation')
        mark(a, colon, 'tok-propertyName')
        mark(colon, colon + 1, 'tok-punctuation')
        for (const p of pieces) {
          const lo = Math.max(p.from, colon + 1)
          if (lo < p.to) mark(lo, p.to, p.kind === 'esc' ? 'tok-punctuation' : 'tok-string')
        }
        return
      }
    }
    if (pieces.every((p) => p.kind === 'raw')) {
      const word = text.slice(start, end)
      if (/^\d+(\.\d+)?$/.test(word)) mark(start, end, 'tok-number')
      else if (/^[A-Za-z][\w.-]*$/.test(word)) mark(start, end, 'tok-keyword') // a method, a subcommand, a verb
      else if (/:\/\/|^[./~][\w./~-]*$/.test(word)) mark(start, end, 'tok-string')
      return
    }
    mixed(pieces, SQL_START.test(text.slice(...innerOf(text, pieces.find((p) => p.kind === 'single') ?? pieces[0]))))
  }

  for (let k = 0; k < toks.length; k++) {
    const tok = toks[k]
    if (tok.type === 'cont') mark(tok.from, tok.to, 'tok-punctuation')
    else if (tok.type === 'comment') mark(tok.from, tok.to, 'tok-comment')
    else if (tok.type === 'op') {
      mark(tok.from, tok.to, 'tok-punctuation')
      if (tok.op === '|' || tok.op === '||' || tok.op === '&&' || tok.op === ';') {
        command = true
        flag = ''
      }
    } else {
      const pieces = tok.pieces ?? []
      const first = pieces[0]
      // PowerShell's `'Name' = 'value'`: a quoted word before `=` is a key.
      const isKey = ps && toks[k + 1]?.type === 'op' && toks[k + 1].op === '='
      if (!command && first?.kind === 'raw') {
        const m = /^--?[A-Za-z][\w-]*/.exec(text.slice(first.from, first.to))
        if (m) {
          mark(first.from, first.from + m[0].length, 'tok-number')
          let at = first.from + m[0].length
          if (text[at] === '=' && at < first.to) {
            mark(at, at + 1, 'tok-punctuation')
            at++
          }
          const rest = [{ ...first, from: at }, ...pieces.slice(1)].filter((p) => p.to > p.from)
          if (!rest.length) flag = m[0]
          else {
            value(rest, m[0], false)
            flag = ''
          }
          continue
        }
      }
      if (pieces.length) value(pieces, flag, isKey)
      flag = ''
    }
  }
}

/** "Name: value": the name as a key, the value as a string. */
function markHeader(text: string, from: number, to: number, mark: Mark) {
  const colon = text.indexOf(':', from)
  if (colon < 0 || colon >= to) {
    mark(from, to, 'tok-string')
    return
  }
  mark(from, colon, 'tok-propertyName')
  mark(colon, colon + 1, 'tok-punctuation')
  mark(colon + 1, to, 'tok-string')
}

const httpRequestLine = /^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|QUERY|[A-Z][A-Z-]*)(\s+)(\S+)(\s+HTTP\/[\d.]+)?\s*$/

/** A .http file: request lines, header lines, a body after the blank line, ### and # comments. */
function markHttp(text: string, mark: Mark) {
  let at = 0
  let part: 'start' | 'headers' | 'body' = 'start'
  let bodyFrom = -1
  const endBody = (to: number) => {
    if (bodyFrom >= 0 && /^\s*[{[]/.test(text.slice(bodyFrom, to))) markJson(text, bodyFrom, to, mark)
    bodyFrom = -1
  }
  for (const line of text.split('\n')) {
    const from = at
    const to = at + line.length
    at = to + 1
    if (/^\s*(#|\/\/)/.test(line)) {
      endBody(from)
      mark(from, to, 'tok-comment')
      if (/^#{3,}/.test(line)) part = 'start'
    } else if (part === 'body') {
      if (bodyFrom < 0) bodyFrom = from
    } else if (line.trim() === '') {
      if (part === 'headers') part = 'body'
    } else if (part === 'start') {
      const m = httpRequestLine.exec(line)
      if (m) {
        mark(from, from + m[1].length, 'tok-keyword')
        const url = from + m[1].length + m[2].length
        mark(url, url + m[3].length, 'tok-string')
        if (m[4]) mark(url + m[3].length, to, 'tok-meta')
      } else {
        mark(from, to, 'tok-string')
      }
      part = 'headers'
    } else {
      markHeader(text, from, to, mark)
    }
  }
  endBody(text.length)
}

/** Above this many characters a text is shown plain: colouring a body this large puts tens of thousands of spans in one <pre>. Before: 200_000. */
export const HIGHLIGHT_LIMIT = 50_000

/**
 * Splits text into runs that share one set of classes. Each character holds the number of its class in a typed array
 * (a later mark wins), and the runs are cut out of the text as slices.
 * Before: one string cell per character and one concatenation per character, which made a 256 KiB body slow.
 */
export function highlight(text: string, lang: CodeLang): Segment[] {
  if (!text) return []
  if (text.length > HIGHLIGHT_LIMIT) return [{ text, cls: '' }]
  const names: string[] = ['']
  const ids = new Map<string, number>([['', 0]])
  const idOf = (cls: string) => {
    let id = ids.get(cls)
    if (id === undefined) {
      id = names.length
      names.push(cls)
      ids.set(cls, id)
    }
    return id
  }
  const classes = new Uint16Array(text.length)
  const mark: Mark = (from, to, cls) => classes.fill(idOf(cls), Math.max(0, from), Math.min(text.length, to))
  if (lang === 'curl' || lang === 'shell') markShell(text, 0, text.length, false, mark)
  else if (lang === 'powershell') markShell(text, 0, text.length, true, mark)
  else if (lang === 'http') markHttp(text, mark)
  else if (lang !== 'text') highlightTree(parsers[lang].parse(text), classHighlighter, mark)
  const template = idOf('tok-template')
  for (const m of text.matchAll(templatePattern)) classes.fill(template, m.index, m.index + m[0].length)
  const out: Segment[] = []
  let from = 0
  for (let i = 1; i <= text.length; i++) {
    if (i === text.length || classes[i] !== classes[from]) {
      out.push({ text: text.slice(from, i), cls: names[classes[from]] })
      from = i
    }
  }
  return out
}
