import { describe, expect, it } from 'vitest'
import { childPath, matches } from './jsonpath'
import { decodeJwt, describeValue, valueAt, visiblePaths } from './jsonvalue'

const doc = { a: { 'x-id': [10, { b: "it's" }] }, s: 'text' }

describe('valueAt', () => {
  it.each([
    ['$', doc],
    ['$.a["x-id"]'.replace('["x-id"]', "['x-id'][0]"), 10],
    ["$.a['x-id'][1].b", "it's"],
    ['$.s', 'text'],
  ])('should read %s', (path, want) => {
    expect(valueAt(doc, path)).toEqual(want)
  })
  it('should find what childPath wrote, for every member', () => {
    const p = childPath(childPath('$', 'a'), 'x-id')
    expect(valueAt(doc, childPath(p, 1))).toEqual({ b: "it's" })
    expect(valueAt(doc, childPath(childPath(p, 1), 'b'))).toBe("it's")
  })
  it('should say undefined for a path that leads nowhere', () => {
    expect(valueAt(doc, '$.nope')).toBeUndefined()
    expect(valueAt(doc, '$.s.deeper')).toBeUndefined()
    expect(valueAt(doc, 'a.b')).toBeUndefined()
  })
})

describe('describeValue', () => {
  it('should lay out a string that holds JSON and leave other text alone', () => {
    expect(describeValue('{"a":1}').pretty).toBe('{\n  "a": 1\n}')
    expect(describeValue('{not json').pretty).toBe('')
    expect(describeValue('hello').pretty).toBe('')
  })
  it('should call a value long when the row would clip it', () => {
    expect(describeValue('x'.repeat(200)).long).toBe(true)
    expect(describeValue('a\nb').long).toBe(true)
    expect(describeValue(42).long).toBe(false)
  })
  it('should read a JWT open without checking it', () => {
    const b64 = (o: object) => btoa(JSON.stringify(o)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
    const token = `${b64({ alg: 'HS256' })}.${b64({ sub: 'ada', exp: 1 })}.sig`

    expect(decodeJwt(token)).toEqual({ header: { alg: 'HS256' }, payload: { sub: 'ada', exp: 1 } })
    expect(describeValue(token).jwt?.payload).toEqual({ sub: 'ada', exp: 1 })
    expect(decodeJwt('a.b.c')).toBeNull()
    expect(decodeJwt('not a token')).toBeNull()
  })
})

describe('visiblePaths', () => {
  it('should keep what matches and what holds a match, as the per-row scan did', () => {
    const data = { users: [{ name: 'Ada', age: 36 }, { name: 'Bob', age: 41 }], meta: { total: 2 } }
    const set = visiblePaths(data, 'ada', childPath)

    expect([...set].sort()).toEqual(['$', '$.users', '$.users[0]', '$.users[0].name'].sort())
    // The old rule, row by row: a row shows when it or something under it matches.
    expect(matches(data.users[1], '1', 'ada')).toBe(false)
    expect(set.has('$.users[1]')).toBe(false)
  })
  it('should be empty for no query', () => {
    expect(visiblePaths({ a: 1 }, '', childPath).size).toBe(0)
  })
})
