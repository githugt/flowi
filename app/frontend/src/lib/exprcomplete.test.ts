import { describe, expect, it } from 'vitest'
import { bodyPaths, CHECK_SUGGEST, DEFAULT_PATHS, DEFAULT_SUGGEST, inTemplate, pickOf, suggestFor, UNBOUNDED_SUGGEST, type Item } from './exprcomplete'

const vocab: Item[] = [
  { insert: 'status', detail: '' },
  { insert: 'body.', detail: '' },
  { insert: 'body.items[0].id', detail: '' },
  { insert: 'len(', detail: '' },
  { insert: 'all_messages', detail: '' },
]
const at = (text: string, caret = text.length) => suggestFor(text, caret, vocab)

describe('suggestFor', () => {
  it('offers the entries that start with the word before the caret', () => {
    const s = at('sta')

    expect(s?.items.map((i) => i.insert)).toEqual(['status'])
    expect(s).toMatchObject({ from: 0, to: 3 })
  })

  it('replaces only the last word of a longer test', () => {
    const s = at('status == 200 and bo')

    expect(s?.from).toBe(18)
    expect(s?.items.map((i) => i.insert)).toContain('body.')
  })

  it('completes a dotted path with array positions', () => {
    const s = at('body.items[0].')

    expect(s?.items.map((i) => i.insert)).toEqual(['body.items[0].id'])
  })

  it('ignores case', () => {
    expect(at('ALL')?.items[0].insert).toBe('all_messages')
  })

  it('offers nothing inside a quoted text', () => {
    expect(at('body.name == "sta')).toBeNull()
  })

  it('offers nothing inside an open template, which has its own completion', () => {
    expect(at('Bearer {{sta')).toBeNull()
  })

  it('offers nothing after a space or for a finished word', () => {
    expect(at('status == ')).toBeNull()
    expect(at('status')).toBeNull()
  })

  it('works from the caret, not the end of the text', () => {
    const s = at('sta == 200', 3)

    expect(s?.items[0].insert).toBe('status')
  })
})

describe('inTemplate', () => {
  it('is true only between {{ and }}', () => {
    expect(inTemplate('a {{b', 5)).toBe(true)
    expect(inTemplate('a {{b}} c', 9)).toBe(false)
  })
})

describe('bodyPaths', () => {
  it('lists the fields of a body, a list by its first item', () => {
    const paths = bodyPaths({ id: 1, user: { name: 'a' }, items: [{ sku: 'x' }], 'x-id': 2 }, 'body', 'last response')

    expect(paths.map((p) => p.insert)).toEqual(['body', 'body.id', 'body.user', 'body.user.name', 'body.items', 'body.items[0]', 'body.items[0].sku'])
  })

  it('stops at the depth limit', () => {
    const paths = bodyPaths({ a: { b: { c: 1 } } }, 'body', '', { ...DEFAULT_PATHS, depth: 2 })

    expect(paths.map((p) => p.insert)).toEqual(['body', 'body.a', 'body.a.b'])
  })
})

// Before: picking `env.base_url` inside {{ left "{{env.base_url" open, and `$int` wrote no arguments.
describe('pickOf', () => {
  it('closes a template that is not closed yet, and keeps the caret after the braces', () => {
    const pick = pickOf({ insert: 'env.var1', detail: '' }, '', false)

    expect(pick.text).toBe('env.var1}}')
    expect(pick.select).toEqual([10, 10])
  })
  it('does not close it twice when the braces are already there', () => {
    const pick = pickOf({ insert: 'env.var1', detail: '' }, '}} tail', false)

    expect(pick.text).toBe('env.var1')
    expect(pick.select).toEqual([10, 10])
  })
  it('leaves a namespace open with the caret after its dot, so the names in it are offered next', () => {
    const pick = pickOf({ insert: 'vars.', detail: '' }, '', false)

    expect(pick.text).toBe('vars.')
    expect(pick.select).toEqual([5, 5])
  })
  it('writes a function with its arguments and selects them so typing replaces them', () => {
    const pick = pickOf({ insert: '$int', detail: '(min, max) Whole number', apply: '$int(min, max)' }, '', false)

    expect(pick.text).toBe('$int(min, max)}}')
    expect(pick.select).toEqual([5, 13])
  })
  it('leaves a bare expression as it is, with no braces', () => {
    const pick = pickOf({ insert: 'len(', detail: '' }, '', true)

    expect(pick.text).toBe('len(')
    expect(pick.select).toEqual([4, 4])
  })
})

// Before: the limit was a bare default argument, so a test could not ask for every entry and a list longer than the
// limit lost its tail without any test noticing.
describe('suggestFor options', () => {
  const many: Item[] = Array.from({ length: 30 }, (_, i) => ({ insert: `body.field${String(i).padStart(2, '0')}`, detail: '' }))

  it('lists the first entries of the vocabulary, in its order, up to the default limit', () => {
    const s = suggestFor('body.f', 6, many)

    expect(s?.items.map((i) => i.insert)).toEqual(many.slice(0, DEFAULT_SUGGEST.limit).map((i) => i.insert))
  })
  it('lists every entry that matches when it is unbounded', () => {
    const s = suggestFor('body.f', 6, many, UNBOUNDED_SUGGEST)

    expect(s?.items.map((i) => i.insert)).toEqual(many.map((i) => i.insert))
  })
  it('takes a limit of its own, and the same options can be used again', () => {
    const three = { ...DEFAULT_SUGGEST, limit: 3 }

    const a = suggestFor('body.f', 6, many, three)
    const b = suggestFor('body.f', 6, many, three)

    expect(a?.items).toHaveLength(3)
    expect(b).toEqual(a)
  })
  it('keeps the shared options from being changed', () => {
    expect(Object.isFrozen(DEFAULT_SUGGEST)).toBe(true)
    expect(Object.isFrozen(UNBOUNDED_SUGGEST)).toBe(true)
    expect(Object.isFrozen(DEFAULT_PATHS)).toBe(true)
  })
})

describe('bodyPaths options', () => {
  const body = { a: { b: { c: { d: { e: 1 } } } }, list: [{ id: 1 }] }

  it('stops at the default depth', () => {
    const paths = bodyPaths(body, 'body', '').map((p) => p.insert)

    expect(paths).toContain('body.a.b.c.d')
    expect(paths).not.toContain('body.a.b.c.d.e')
  })
  it('goes deeper when asked, and says a list by its first item', () => {
    const paths = bodyPaths(body, 'body', '', { ...DEFAULT_PATHS, depth: 6 }).map((p) => p.insert)

    expect(paths).toContain('body.a.b.c.d.e')
    expect(paths).toEqual(expect.arrayContaining(['body.list[0]', 'body.list[0].id']))
  })
  it('lists at most maxPaths of them, the prefix first', () => {
    const wide = Object.fromEntries(Array.from({ length: 50 }, (_, i) => [`k${i}`, i]))

    const paths = bodyPaths(wide, 'body', '', { ...DEFAULT_PATHS, maxPaths: 5 }).map((p) => p.insert)

    expect(paths).toEqual(['body', 'body.k0', 'body.k1', 'body.k2', 'body.k3'])
  })
})

// Before: nothing was offered after {{ in a check, as the template completion "owns" it, but a check has none: typing
// response.body contains {{exa gave no suggestion at all, though the same word is offered without the braces.
describe('suggestFor between braces', () => {
  const names: Item[] = [
    { insert: 'example_id', detail: 'kept by create' },
    { insert: 'example_name', detail: '' },
    { insert: 'body.id', detail: '' },
    { insert: 'status', detail: '' },
  ]
  const check = (text: string) => suggestFor(text, text.length, names, CHECK_SUGGEST)?.items.map((i) => i.insert) ?? null

  it('offers the words of an expression after an open {{ when the field asks for it', () => {
    expect(check('response.body contains {{exa')).toEqual(['example_id', 'example_name'])
    expect(check('{{ example_n')).toEqual(['example_name'])
    expect(check('{{body.')).toEqual(['body.id'])
  })
  it('offers them inside a quoted text too, where the braces are', () => {
    expect(check('response.body contains "{{exa')).toEqual(['example_id', 'example_name'])
    expect(check("body.name == '{{ex")).toEqual(['example_id', 'example_name'])
  })
  it('does not offer a word that is plain text inside the quotes, or one after the braces closed', () => {
    expect(check('body.name == "exa')).toBeNull()
    expect(check('body.name == "{{example_id}} exa')).toBeNull()
    expect(check('{{example_id}} == sta')).toEqual(['status'])
  })
  it('does not offer words inside a quote that opens after the braces', () => {
    expect(check('{{ x == "exa')).toBeNull()
  })
  it('leaves the words between braces to the template completion by default', () => {
    expect(suggestFor('{{exa', 5, names)).toBeNull()
    expect(suggestFor('"{{exa', 6, names)).toBeNull()
    expect(suggestFor('{{exa', 5, names, DEFAULT_SUGGEST)).toBeNull()
  })
})
