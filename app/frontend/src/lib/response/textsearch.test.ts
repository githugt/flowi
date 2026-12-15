import { describe, expect, it } from 'vitest'
import { MATCH_LIMIT } from './jsonpath'
import { cutAt, findText } from './textsearch'

describe('findText', () => {
  it('Given a query in other case Then it finds each place, in order', () => {
    expect(findText('Name, name, NAME', 'name')).toEqual([{ from: 0, to: 4 }, { from: 6, to: 10 }, { from: 12, to: 16 }])
  })
  it('Given characters a pattern would read Then they are searched as they are', () => {
    expect(findText('a.b (c) [d] a.b', 'a.b')).toHaveLength(2)
    expect(findText('(c) [d]', '(c) [')).toEqual([{ from: 0, to: 5 }])
  })
  it('Given no query or no text Then nothing is found', () => {
    expect(findText('abc', '')).toEqual([])
    expect(findText('', 'a')).toEqual([])
  })
  it('Given more places than the limit Then it stops at the limit', () => {
    expect(findText('x'.repeat(MATCH_LIMIT + 50), 'x')).toHaveLength(MATCH_LIMIT)
  })
})

describe('cutAt', () => {
  it('cuts the text at the matches and says which one the search is at', () => {
    const found = findText('one two one', 'one')

    expect(cutAt('one two one', found, 1)).toEqual([
      { text: 'one', hit: true, current: false },
      { text: ' two ', hit: false, current: false },
      { text: 'one', hit: true, current: true },
    ])
  })
  it('Given no matches Then the text is one piece', () => {
    expect(cutAt('abc', [], -1)).toEqual([{ text: 'abc', hit: false, current: false }])
  })
})
