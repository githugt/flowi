// Prettify for the query box: the document re-indented by its braces, one field to a line, arguments and variable
// definitions on the line that holds them. It reads tokens, not a grammar, so it never needs a schema and never
// changes what the query says: only the white space between tokens (commas between fields go, since GraphQL
// ignores them). Comments stay where they were written.
// Before: a pasted one-line query had to be broken up by hand.

interface Tok {
  kind: 'word' | 'string' | 'comment' | 'punct'
  text: string
  nlBefore: boolean
}

export interface Pretty {
  text: string
  /** Why the text was left as it was ("" when it was formatted). */
  error: string
}

function tokenize(src: string): Tok[] | string {
  const toks: Tok[] = []
  let nl = false
  let i = 0
  while (i < src.length) {
    const c = src[i]
    if (c === '\n') {
      nl = true
      i++
    } else if (/\s/.test(c) || c === '﻿') {
      i++
    } else if (c === '#') {
      const end = src.indexOf('\n', i)
      const to = end < 0 ? src.length : end
      toks.push({ kind: 'comment', text: src.slice(i, to).trimEnd(), nlBefore: nl })
      nl = false
      i = to
    } else if (src.startsWith('"""', i)) {
      const end = src.indexOf('"""', i + 3)
      if (end < 0) return 'a block string is not closed'
      toks.push({ kind: 'string', text: src.slice(i, end + 3), nlBefore: nl })
      nl = false
      i = end + 3
    } else if (c === '"') {
      let j = i + 1
      while (j < src.length && src[j] !== '"' && src[j] !== '\n') j += src[j] === '\\' ? 2 : 1
      if (src[j] !== '"') return 'a string is not closed'
      toks.push({ kind: 'string', text: src.slice(i, j + 1), nlBefore: nl })
      nl = false
      i = j + 1
    } else if (src.startsWith('...', i)) {
      toks.push({ kind: 'punct', text: '...', nlBefore: nl })
      nl = false
      i += 3
    } else if ('{}()[]:=!@$&|,'.includes(c)) {
      toks.push({ kind: 'punct', text: c, nlBefore: nl })
      nl = false
      i++
    } else {
      const m = /^[^\s{}()[\]:=!@$&|,#"]+/.exec(src.slice(i))
      if (!m) return 'unexpected character ' + c
      toks.push({ kind: 'word', text: m[0], nlBefore: nl })
      nl = false
      i += m[0].length
    }
  }
  return toks
}

type Frame = 'sel' | 'obj' | 'paren' | 'list'
const operationWords = new Set(['query', 'mutation', 'subscription'])

/** prettifyGraphQL re-lays src; src itself comes back with an error when it cannot be read (unbalanced brackets, an open string). */
export function prettifyGraphQL(src: string): Pretty {
  const toks = tokenize(src)
  if (typeof toks === 'string') return { text: src, error: 'Not formatted: ' + toks + '.' }
  const lines: string[] = []
  const stack: Frame[] = []
  let line = ''
  let indent = 0
  let blank = false
  let prev: Tok | undefined
  let prev2: Tok | undefined
  const inline = () => stack.some((f) => f !== 'sel')
  const pad = () => '  '.repeat(indent + (stack.length > 0 && stack[stack.length - 1] !== 'sel' ? 1 : 0))
  const flush = () => {
    if (line.trim() !== '') lines.push(line.trimEnd())
    line = ''
  }
  const fail = (why: string): Pretty => ({ text: src, error: 'Not formatted: ' + why + '.' })

  // Whether t is written after prev with a space between: not inside a pair of brackets, around a colon or
  // a bang, after $ or @, or between ... and a name.
  const spaced = (t: Tok): boolean => {
    if (!prev || line === '') return false
    const p = prev.text
    if (['(', '[', '$', '@'].includes(p)) return false
    if (p === '{' && inline()) return t.text !== '}'
    if (p === '...') return t.text === 'on' || t.kind !== 'word'
    if ([')', ']', ',', ':', '!'].includes(t.text)) return false
    if (t.text === '(') return stack.length === 0 && prev.kind === 'word' && operationWords.has(p)
    if (t.text === '}' && inline()) return p !== '{'
    return true
  }
  // A new line starts at a field, a fragment spread or an inline fragment of a selection set, unless the word
  // goes on what came before it (an alias target, a spread's name, a directive's name, the type after "on").
  const startsItem = (t: Tok): boolean => {
    if (!prev || stack[stack.length - 1] !== 'sel') return false
    if (t.kind !== 'word' && t.text !== '...') return false
    if (prev.text === ':' || prev.text === '...' || prev.text === '@') return false
    return !(prev.text === 'on' && prev2?.text === '...')
  }
  const add = (t: Tok) => {
    if (line === '') line = pad()
    else if (spaced(t)) line += ' '
    line += t.text
  }

  for (const t of toks) {
    if (blank) {
      flush()
      lines.push('')
      blank = false
    }
    if (t.kind === 'comment') {
      if (t.nlBefore || line === '') {
        flush()
        add(t)
      } else line += ' ' + t.text
      flush()
    } else if (t.text === '{' && !inline()) {
      add(t)
      flush()
      stack.push('sel')
      indent++
    } else if (t.text === '{') {
      add(t)
      stack.push('obj')
    } else if (t.text === '}') {
      const top = stack.pop()
      if (top === 'sel') {
        flush()
        indent--
        add(t)
        if (indent === 0) {
          flush()
          blank = true
        }
      } else if (top === 'obj') add(t)
      else return fail(top === undefined ? 'a } has no opening brace' : 'a } closes a ' + (top === 'paren' ? '(' : '[') + ' that is still open')
    } else if (t.text === '(' || t.text === '[') {
      add(t)
      stack.push(t.text === '(' ? 'paren' : 'list')
    } else if (t.text === ')' || t.text === ']') {
      const top = stack.pop()
      if (top !== (t.text === ')' ? 'paren' : 'list')) return fail('a ' + t.text + ' has no opening ' + (t.text === ')' ? '(' : '['))
      add(t)
    } else if (t.text === ',' && !inline()) {
      // Commas between fields mean nothing to GraphQL.
    } else {
      if (startsItem(t)) flush()
      add(t)
    }
    if (!(t.kind === 'punct' && t.text === ',' && !inline())) {
      prev2 = prev
      prev = t
    }
  }
  if (stack.length > 0) return fail('a ' + (stack[stack.length - 1] === 'sel' || stack[stack.length - 1] === 'obj' ? '{' : stack[stack.length - 1] === 'paren' ? '(' : '[') + ' is not closed')
  flush()
  while (lines.length > 0 && lines[lines.length - 1] === '') lines.pop()
  return { text: lines.join('\n') + (lines.length > 0 ? '\n' : ''), error: '' }
}
