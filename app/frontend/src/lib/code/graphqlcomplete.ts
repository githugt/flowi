// Completing a GraphQL query from the schema the server gave (introspection): the fields of the type the caret is
// in, the arguments of the field it is in the parentheses of, the values of an enum argument, and type names after
// `on` or a variable's colon. It reads the text before the caret the way the tokenizer in graphqllang does, with a
// stack of the braces and parentheses it passed, so it needs no parser and does not mind a half-written query.
// Before: the query box completed nothing; every field name was typed from memory or from the server's docs.
import type { GQLArg, GQLTypeView, GraphQLSchemaView } from '$lib/app/types'

export interface GQLItem {
  insert: string
  detail: string
  info?: string
}

export interface GQLCompletion {
  from: number
  to: number
  items: GQLItem[]
}

type Token = { t: 'name' | 'punct' | 'other'; v: string }

/** Reads `text` into names, punctuation and the rest, leaving out strings and comments. */
function tokens(text: string): Token[] {
  const out: Token[] = []
  let i = 0
  while (i < text.length) {
    const c = text[i]
    if (/\s/.test(c)) i++
    else if (c === '#') {
      while (i < text.length && text[i] !== '\n') i++
    } else if (text.startsWith('"""', i)) {
      const end = text.indexOf('"""', i + 3)
      i = end < 0 ? text.length : end + 3
      out.push({ t: 'other', v: '"' })
    } else if (c === '"') {
      i++
      while (i < text.length && text[i] !== '"' && text[i] !== '\n') i += text[i] === '\\' ? 2 : 1
      i++
      out.push({ t: 'other', v: '"' })
    } else if (text.startsWith('...', i)) {
      out.push({ t: 'punct', v: '...' })
      i += 3
    } else if (/[A-Za-z_]/.test(c)) {
      const m = /^[A-Za-z_]\w*/.exec(text.slice(i))!
      out.push({ t: 'name', v: m[0] })
      i += m[0].length
    } else if (c === '$') {
      const m = /^\$\w*/.exec(text.slice(i))!
      out.push({ t: 'other', v: m[0] })
      i += m[0].length
    } else if ('{}()[]:@!=|&,'.includes(c)) {
      out.push({ t: 'punct', v: c })
      i++
    } else {
      const m = /^[^\s,{}()[\]:@!=|&#"$.A-Za-z_]+/.exec(text.slice(i))
      const v = m ? m[0] : c
      out.push({ t: 'other', v })
      i += v.length || 1
    }
  }
  return out
}

type Frame =
  | { k: 'sel'; type: string | null; name: string | null; onType: string | null; directive: string | null }
  | { k: 'args'; args: GQLArg[]; name: string | null }
  | { k: 'obj'; type: string | null; name: string | null }
  | { k: 'list'; type: string | null }
  | { k: 'vars' }
  | { k: 'value' }

const sel = (type: string | null): Frame => ({ k: 'sel', type, name: null, onType: null, directive: null })

/** The named type inside a written type: "[Order!]!" is Order. */
const named = (written: string) => written.replace(/[[\]!]/g, '')

const ROOTS = ['query', 'mutation', 'subscription'] as const

/**
 * What the word before `caret` can be completed with, or null when the schema has nothing to say there (in a string,
 * a comment, a variable, or a place the language names nothing). The word may be empty: the caller decides whether an
 * empty word completes (a key press does).
 */
export function completeGraphQL(text: string, caret: number, schema: GraphQLSchemaView | null): GQLCompletion | null {
  if (!schema) return null
  const before = text.slice(0, caret)
  const typed = /[A-Za-z_]\w*$/.exec(before)?.[0] ?? ''
  const head = before.slice(0, before.length - typed.length)
  if (/\$\w*$/.test(head) || inLiteral(head)) return null
  const toks = tokens(head)
  const stack: Frame[] = []
  let op: (typeof ROOTS)[number] = 'query'
  let fragmentOn: string | null = null
  const top = () => stack[stack.length - 1]
  const typeOf = (name: string | null): GQLTypeView | undefined => (name ? schema.types[name] : undefined)
  /** The named type of what the argument or input field called `name` takes, in an arguments or an object frame. */
  const valueType = (f: Frame | undefined, name: string | null): string | null => {
    if (!name) return null
    if (f?.k === 'args') return named(f.args.find((a) => a.name === name)?.type ?? '') || null
    if (f?.k === 'obj') return typeOf(f.type)?.fields.find((x) => x.name === name)?.of || null
    return null
  }
  let skipName = false
  toks.forEach((tok, i) => {
    const prev = toks[i - 1]
    const f = top()
    if (tok.t === 'name') {
      if (skipName) {
        skipName = false
        if (f?.k === 'sel') f.directive = tok.v
      } else if (!f) {
        if ((ROOTS as readonly string[]).includes(tok.v)) op = tok.v as typeof op
        else if (prev?.v === 'on') fragmentOn = tok.v
      } else if (f.k === 'sel') {
        if (prev?.v === 'on' && toks[i - 2]?.v === '...') f.onType = tok.v
        else if (tok.v !== 'on' || prev?.v !== '...') {
          f.name = tok.v
          f.directive = null
        }
      } else if (f.k === 'args' || f.k === 'obj') f.name = tok.v
      return
    }
    if (tok.v === '@') skipName = true
    else if (tok.v === '{') {
      if (!f) {
        stack.push(sel(fragmentOn ? fragmentOn : schema[op] || null))
        fragmentOn = null
      } else if (f.k === 'sel') {
        const t = f.onType ?? typeOf(f.type)?.fields.find((x) => x.name === f.name)?.of ?? null
        f.name = f.onType = null
        stack.push(sel(t))
      } else if (f.k === 'args' || f.k === 'obj') stack.push({ k: 'obj', type: valueType(f, f.name), name: null })
      else if (f.k === 'list') stack.push({ k: 'obj', type: f.type, name: null })
      else stack.push({ k: 'value' })
    } else if (tok.v === '(') {
      if (!f) stack.push({ k: 'vars' })
      else if (f.k === 'sel' && f.directive) stack.push({ k: 'args', args: schema.directives.find((d) => d.name === f.directive)?.args ?? [], name: null })
      else if (f.k === 'sel' && f.name) stack.push({ k: 'args', args: typeOf(f.type)?.fields.find((x) => x.name === f.name)?.args ?? [], name: null })
      else stack.push({ k: 'value' })
    } else if (tok.v === '[') {
      if (f?.k === 'args' || f?.k === 'obj') stack.push({ k: 'list', type: valueType(f, f.name) })
      else if (f?.k === 'list') stack.push({ k: 'list', type: f.type })
      else stack.push({ k: 'value' })
    } else if (tok.v === '}' || tok.v === ')' || tok.v === ']') {
      // A closed selection set ends the field it belonged to; closed arguments or a value leave the field's name for its `{`.
      const closed = stack.pop()
      const p = top()
      if (closed?.k === 'sel' && p?.k === 'sel') p.name = p.onType = null
    }
  })

  const last = toks[toks.length - 1]
  const from = caret - typed.length
  const done = (items: GQLItem[]): GQLCompletion | null => {
    const want = typed.toLowerCase()
    const shown = items.filter((x) => x.insert.toLowerCase().startsWith(want) && x.insert !== typed)
    return shown.length ? { from, to: caret, items: shown } : null
  }
  const typeNames = () => Object.keys(schema.types).filter((n) => !n.startsWith('__')).sort().map((n) => ({ insert: n, detail: (schema.types[n]?.kind ?? '').toLowerCase().replace('_', ' '), info: schema.types[n]?.description }))
  const enumValues = (type: string | null) => {
    const values = type ? schema.types[type]?.values : undefined
    return values?.length ? done(values.map((v) => ({ insert: v.name, detail: 'value', info: v.description }))) : null
  }
  if (last?.v === 'on' || (stack.length && top().k === 'vars' && last?.v === ':') || (top()?.k === 'vars' && last?.v === '[')) return done(typeNames())
  const f = top()
  if (!f) {
    if (last?.v === '@') return done(schema.directives.map((d) => ({ insert: d.name, detail: 'directive', info: d.description })))
    if (last) return null // after the operation's name or its variables: nothing to name
    return done([...ROOTS, 'fragment'].map((w) => ({ insert: w, detail: 'keyword' })))
  }
  if (f.k === 'sel') {
    if (last?.v === '@') return done(schema.directives.map((d) => ({ insert: d.name, detail: 'directive', info: d.description })))
    if (last?.v === '...') return done([{ insert: 'on', detail: 'inline fragment' }])
    const t = typeOf(f.type)
    if (!t) return null // a type the schema does not have: nothing to say
    const fields = t.kind === 'OBJECT' || t.kind === 'INTERFACE' ? t.fields : []
    return done([...fields.map((x) => ({ insert: x.name, detail: x.type, info: x.description })), { insert: '__typename', detail: 'String!' }])
  }
  if (f.k === 'args' || f.k === 'obj') {
    // A value: only an enum has a closed list of them.
    if (last?.v === ':') return enumValues(valueType(f, f.name))
    if (last?.t === 'other' || last?.v === '"') return null
    if (f.k === 'args') return done(f.args.map((a) => ({ insert: a.name + ': ', detail: a.type, info: a.description })))
    const t = typeOf(f.type)
    return t?.kind === 'INPUT_OBJECT' ? done(t.fields.map((x) => ({ insert: x.name + ': ', detail: x.type, info: x.description }))) : null
  }
  if (f.k === 'list' && (last?.v === '[' || last?.v === ',')) return enumValues(f.type)
  return null
}

/** Whether the end of `text` is inside a string or a comment, where names are not read. */
function inLiteral(text: string): boolean {
  let i = 0
  while (i < text.length) {
    if (text[i] === '#') {
      const nl = text.indexOf('\n', i)
      if (nl < 0) return true
      i = nl
    } else if (text.startsWith('"""', i)) {
      const end = text.indexOf('"""', i + 3)
      if (end < 0) return true
      i = end + 3
      continue
    } else if (text[i] === '"') {
      i++
      while (i < text.length && text[i] !== '"' && text[i] !== '\n') i += text[i] === '\\' ? 2 : 1
      if (i >= text.length) return true
      if (text[i] === '\n') continue
    }
    i++
  }
  return false
}
