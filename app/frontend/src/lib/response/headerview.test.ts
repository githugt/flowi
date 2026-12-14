import { describe, expect, it } from 'vitest'
import { filterHeaders, isSetCookie, parseSetCookie, markHeaders } from './headerview'
import parts from '../../components/response/Parts.svelte?raw'

const rows = [
  { key: 'Content-Type', value: 'application/json' },
  { key: 'Set-Cookie', value: 'sid=abc123; Path=/; HttpOnly; SameSite=Lax' },
  { key: 'X-RateLimit-Remaining', value: '41' },
]

describe('filterHeaders', () => {
  it('matches the name or the value, ignoring case', () => {
    expect(filterHeaders(rows, 'RATELIMIT').map((r) => r.key)).toEqual(['X-RateLimit-Remaining'])
    expect(filterHeaders(rows, 'json').map((r) => r.key)).toEqual(['Content-Type'])
  })
  it('keeps everything for an empty or blank query', () => {
    expect(filterHeaders(rows, '  ')).toHaveLength(3)
  })
})

describe('parseSetCookie', () => {
  it('splits the cookie from its attributes', () => {
    expect(isSetCookie(rows[1])).toBe(true)
    expect(parseSetCookie(rows[1].value)).toEqual({ name: 'sid', value: 'abc123', attrs: ['Path=/', 'HttpOnly', 'SameSite=Lax'] })
  })
  it('keeps an = inside the value', () => {
    expect(parseSetCookie('t=a=b==').value).toBe('a=b==')
  })
  it('has no name when there is no =', () => {
    expect(parseSetCookie('junk')).toEqual({ name: '', value: 'junk', attrs: [] })
  })
})

describe('copying from the headers', () => {
  it('lets a name or a value be selected, with no button that copies them all', () => {
    // Before: nothing in the table could be selected.
    expect(parts).toContain('table, .line { -webkit-user-select: text; user-select: text;')
    expect(parts).not.toContain('CopyButton')
  })
})

describe('what changed in the headers', () => {
  it('marks a changed and a new header, and keeps a gone one at the end', () => {
    const now = [{ key: 'ETag', value: 'b2' }, { key: 'Vary', value: 'Origin' }, { key: 'Server', value: 'x' }]

    const rows = markHeaders(now, [
      { path: 'etag', kind: 'changed', old: 'a1', new: 'b2' },
      { path: 'x-old', kind: 'removed', old: '1', new: '' },
      { path: 'vary', kind: 'added', old: '', new: 'Origin' },
    ])

    expect(rows.map((r) => [r.key, r.value, r.mark?.kind, r.mark?.was])).toEqual([
      ['ETag', 'b2', 'changed', 'a1'],
      ['Vary', 'Origin', 'added', ''],
      ['Server', 'x', undefined, undefined],
      ['x-old', '1', 'removed', ''],
    ])
  })

  it('says what a repeated header was once', () => {
    const rows = markHeaders([{ key: 'Via', value: 'a' }, { key: 'Via', value: 'c' }], [{ path: 'via', kind: 'changed', old: 'a, b', new: 'a, c' }])

    expect(rows.map((r) => r.mark?.was)).toEqual(['a, b', ''])
  })
})
