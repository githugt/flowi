import { describe, expect, it } from 'vitest'
import { ALL_STARTERS, DEFAULT_STARTERS, echoChecks, startersFor, valueCheck } from './assertstarters'

describe('valueCheck', () => {
  it('pins strings, numbers and booleans, counts lists, and checks the rest exist', () => {
    expect(valueCheck('body.status', 'active')).toBe('body.status == "active"')
    expect(valueCheck('body.n', 3)).toBe('body.n == 3')
    expect(valueCheck('body.ok', true)).toBe('body.ok == true')
    expect(valueCheck('body.items', [1, 2])).toBe('len(body.items) == 2')
    expect(valueCheck('body.owner', { id: 1 })).toBe('body.owner != empty')
    expect(valueCheck('body.gone', null)).toBe('body.gone == empty')
  })
  it('does not pin a long text, only that it is there', () => {
    expect(valueCheck('body.text', 'x'.repeat(41))).toBe('body.text != empty')
  })
})

describe('startersFor', () => {
  it('offers nothing before a response', () => {
    expect(startersFor(null)).toEqual([])
  })
  it('offers the status, the time and the top-level JSON fields', () => {
    // Before: the Checks tab offered no suggestion from the response.
    const lines = startersFor({ code: '200', bodyJson: { id: 7, name: 'Rex', tags: ['a'], 'odd key': 1 } }).map((s) => s.line)

    expect(lines).toEqual(['status == 200', 'status >= 200 and status < 300', 'response.time < 1s', 'body.id == 7', 'body.name == "Rex"', 'len(body.tags) == 1'])
  })
  it('offers a non-empty check for a list body', () => {
    expect(startersFor({ code: '200', bodyJson: [1] }).map((s) => s.line)).toContain('len(body) > 0')
  })
  it('skips the status for a code that is not a number', () => {
    expect(startersFor({ code: '', bodyJson: undefined }).map((s) => s.line)).toEqual(['response.time < 1s'])
  })
})

// Before: no starter compared the response with what the request sent, or looked at the content type.
describe('echoChecks', () => {
  it('offers a field the response gives back with the value that was sent', () => {
    const got = echoChecks({ content: 'v2', name: 'a', n: 3 }, { id: 71, content: 'v2', name: 'other', n: 3 })

    expect(got.map((s) => s.line)).toEqual(['body.content == request.json.content', 'body.n == request.json.n'])
  })
  it('offers nothing without a JSON object on both sides', () => {
    expect(echoChecks(undefined, { a: 1 })).toEqual([])
    expect(echoChecks({ a: 1 }, [1])).toEqual([])
  })
  it('is part of the starters, after the response fields, and the content type has one', () => {
    const lines = startersFor({ code: '200', contentType: 'application/json', bodyJson: { content: 'v2' } }, { content: 'v2' }).map((s) => s.line)

    expect(lines).toContain('headers["content-type"] contains "json"')
    expect(lines.at(-1)).toBe('body.content == request.json.content')
  })
})

// What the pills offer, by what the response looks like. The order is what a person reads: the status, how fast, the
// content type, the fields of the body, then what it gives back of the request.
describe('startersFor by scenario', () => {
  const lines = (...args: Parameters<typeof startersFor>) => startersFor(...args).map((s) => s.line)

  it('a JSON object: status, time, content type, then each field, then what was sent', () => {
    const got = lines({ code: '201', contentType: 'application/json; charset=utf-8', bodyJson: { id: 7, name: 'Rex' } }, { name: 'Rex' })

    expect(got).toEqual([
      'status == 201',
      'status >= 200 and status < 300',
      'response.time < 1s',
      'headers["content-type"] contains "json"',
      'body.id == 7',
      'body.name == "Rex"',
      'body.name == request.json.name',
    ])
  })
  it('an error status has no 2xx pill', () => {
    for (const code of ['400', '404', '500', '301']) {
      expect(lines({ code, bodyJson: undefined })).toEqual([`status == ${code}`, 'response.time < 1s'])
    }
  })
  it('a list body is checked for being non-empty, with no fields', () => {
    expect(lines({ code: '200', bodyJson: [{ id: 1 }] })).toEqual(['status == 200', 'status >= 200 and status < 300', 'response.time < 1s', 'len(body) > 0'])
  })
  it('a body that is not JSON (text, HTML, empty) has no field pills', () => {
    for (const bodyJson of [undefined, null, 'plain text', 42]) {
      expect(lines({ code: '200', contentType: 'text/html', bodyJson })).toEqual(['status == 200', 'status >= 200 and status < 300', 'response.time < 1s'])
    }
  })
  it('the content type pill needs a JSON content type, whatever its case', () => {
    expect(lines({ code: '200', contentType: 'Application/JSON', bodyJson: {} })).toContain('headers["content-type"] contains "json"')
    expect(lines({ code: '200', contentType: 'application/vnd.api+json', bodyJson: {} })).toContain('headers["content-type"] contains "json"')
    expect(lines({ code: '200', contentType: 'text/html', bodyJson: {} })).not.toContain('headers["content-type"] contains "json"')
    expect(lines({ code: '200', bodyJson: {} })).not.toContain('headers["content-type"] contains "json"')
  })
  it('each kind of value gets the check that fits it', () => {
    const got = lines({ code: '200', bodyJson: { name: 'Rex', n: 3, ok: false, tags: ['a', 'b'], owner: { id: 1 }, gone: null, long: 'x'.repeat(41) } }, undefined, ALL_STARTERS)

    expect(got.slice(3)).toEqual(['body.name == "Rex"', 'body.n == 3', 'body.ok == false', 'len(body.tags) == 2', 'body.owner != empty', 'body.gone == empty', 'body.long != empty'])
  })
  it('a key that cannot be written as a name is left out', () => {
    expect(lines({ code: '200', bodyJson: { 'odd key': 1, 'a-b': 2, _ok: 3, '1st': 4 } }).slice(3)).toEqual(['body._ok == 3'])
  })
  it('lists the first fields of the default, and every field when asked', () => {
    const wide = Object.fromEntries(Array.from({ length: 10 }, (_, i) => [`f${i}`, i]))

    const byDefault = lines({ code: '200', bodyJson: wide }).filter((l) => l.startsWith('body.'))
    const all = lines({ code: '200', bodyJson: wide }, undefined, ALL_STARTERS).filter((l) => l.startsWith('body.'))

    expect(byDefault).toEqual(Array.from({ length: DEFAULT_STARTERS.maxFields }, (_, i) => `body.f${i} == ${i}`))
    expect(all).toHaveLength(10)
  })
  it('echoes at most three fields of the request by default, and all when asked', () => {
    const sent = { a: 1, b: 2, c: 3, d: 4, e: 5 }
    const body = { ...sent, id: 9 }

    const echoes = (opts?: Parameters<typeof startersFor>[2]) => lines({ code: '200', bodyJson: body }, sent, opts).filter((l) => l.includes('request.json'))

    expect(echoes()).toHaveLength(DEFAULT_STARTERS.maxEchoes)
    expect(echoes(ALL_STARTERS)).toHaveLength(5)
    expect(echoes({ maxFields: 0, maxEchoes: 2 })).toEqual(['body.a == request.json.a', 'body.b == request.json.b'])
  })
  it('does not echo a value that changed, a field the response lacks, or one that is not a plain value', () => {
    expect(echoChecks({ a: 1, b: 2, c: { d: 1 }, e: [1], f: null }, { a: 9, c: { d: 1 }, e: [1], f: null })).toEqual([])
  })
  it('does not echo an unquoted key, or a string that differs by type', () => {
    expect(echoChecks({ 'x-y': 1, n: '3' }, { 'x-y': 1, n: 3 })).toEqual([])
  })
  it('keeps the shared options from being changed', () => {
    expect(Object.isFrozen(DEFAULT_STARTERS)).toBe(true)
    expect(Object.isFrozen(ALL_STARTERS)).toBe(true)
  })
})
