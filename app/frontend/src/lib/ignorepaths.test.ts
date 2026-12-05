import { describe, expect, it } from 'vitest'
import { childPath } from './jsonpath'
import { ignorePattern, isIgnored, MAX_IGNORED, parseDiffPath, parseIgnored, parseSteps, patternMatches, treePathOf, withoutPattern, withPattern } from './ignorepaths'

describe('treePathOf', () => {
  it('writes a plain name and an index the way the tree does', () => {
    expect(treePathOf('$.items[3].price')).toBe('$.items[3].price')
    expect(treePathOf('$')).toBe('$')
  })

  it('writes a key respdiff quotes the way the tree quotes it', () => {
    // Before: respdiff wrote ["x id"] and the tree ['x id'], so the mark never found its row.
    expect(treePathOf('$["x id"].a')).toBe("$['x id'].a")
  })

  it('writes a key that respdiff leaves plain but the tree quotes', () => {
    expect(treePathOf('$.x-id')).toBe(childPath('$', 'x-id'))
    expect(treePathOf('$.x-id')).toBe("$['x-id']")
    expect(treePathOf('$.9lives')).toBe("$['9lives']")
  })

  it('keeps a key with a dot, a bracket or a quote in it whole', () => {
    expect(treePathOf('$["a.b"]["c[0]"]')).toBe("$['a.b']['c[0]']")
    expect(treePathOf('$["it\'s"]')).toBe(childPath('$', "it's"))
    expect(treePathOf('$["say \\"hi\\""]')).toBe(childPath('$', 'say "hi"'))
  })

  it('treats a numeric string key as a key and a number as a position', () => {
    expect(treePathOf('$["0"]')).toBe("$['0']")
    expect(treePathOf('$[0]')).toBe('$[0]')
  })

  it('says nothing for what is not a path of a JSON body', () => {
    expect(['line 12', 'lines 3–9', 'content-type', 'body', '$.', '$.a[', '$.a[x]', '$["a"'].map(treePathOf)).toEqual([null, null, null, null, null, null, null, null])
  })
})

describe('parseDiffPath', () => {
  it('splits a path into keys and positions', () => {
    expect(parseDiffPath('$.a[2]["b c"].d')).toEqual(['a', 2, 'b c', 'd'])
  })
})

describe('ignorePattern', () => {
  it('turns every list position into [*], so one click covers every item', () => {
    expect(ignorePattern('$.items[0].id')).toBe('$.items[*].id')
    expect(ignorePattern('$.groups[2].items[7].at')).toBe('$.groups[*].items[*].at')
  })

  it('leaves a path with no list as it is, and quotes a key the tree quotes', () => {
    expect(ignorePattern('$.meta.created_at')).toBe('$.meta.created_at')
    expect(ignorePattern("$['x-id']")).toBe("$['x-id']")
  })

  it('says nothing for a path that is not one of the body', () => {
    expect(ignorePattern('line 3')).toBeNull()
  })
})

describe('patternMatches', () => {
  it('matches the same place', () => {
    expect(patternMatches('$.meta.created_at', '$.meta.created_at')).toBe(true)
    expect(patternMatches('$.meta.created_at', '$.meta.updated_at')).toBe(false)
  })

  it('matches any position of a list at [*], and only a position', () => {
    expect(patternMatches('$.items[*].id', '$.items[0].id')).toBe(true)
    expect(patternMatches('$.items[*].id', '$.items[41].id')).toBe(true)
    expect(patternMatches('$.items[*].id', "$.items['0'].id")).toBe(false)
  })

  it('does not match a field below or above the pattern', () => {
    expect(patternMatches('$.items[*]', '$.items[0].id')).toBe(false)
    expect(patternMatches('$.items[*].id', '$.items[0]')).toBe(false)
    expect(patternMatches('$.items[*].id', '$.other[0].id')).toBe(false)
  })

  it('treats a key named * as a key, not as a wildcard', () => {
    expect(patternMatches("$['*']", '$.a')).toBe(false)
    expect(patternMatches("$['*']", "$['*']")).toBe(true)
  })

  it('does not match a pattern it cannot read', () => {
    expect(patternMatches('nonsense', '$.a')).toBe(false)
  })
})

describe('isIgnored', () => {
  it('is true when any pattern covers the path', () => {
    const patterns = ['$.id', '$.items[*].created_at']

    expect([isIgnored('$.id', patterns), isIgnored('$.items[3].created_at', patterns), isIgnored('$.items[3].qty', patterns), isIgnored('$.id', [])]).toEqual([true, true, false, false])
  })
})

describe('withPattern and withoutPattern', () => {
  it('adds a pattern once', () => {
    expect(withPattern(withPattern([], '$.id'), '$.id')).toEqual(['$.id'])
  })

  it('does not change the list it was given', () => {
    const before = ['$.a']

    withPattern(before, '$.b')
    withoutPattern(before, '$.a')

    expect(before).toEqual(['$.a'])
  })

  it('keeps the newest patterns when there are too many', () => {
    let list: string[] = []
    for (let i = 0; i < MAX_IGNORED + 5; i++) list = withPattern(list, `$.f${i}`)

    expect(list).toHaveLength(MAX_IGNORED)
    expect(list.at(-1)).toBe(`$.f${MAX_IGNORED + 4}`)
  })

  it('takes a pattern out', () => {
    expect(withoutPattern(['$.a', '$.b'], '$.a')).toEqual(['$.b'])
  })
})

describe('parseIgnored', () => {
  it('reads what was stored', () => {
    expect(parseIgnored('{"r:a:b":["$.id","$.items[*].at"]}')).toEqual({ 'r:a:b': ['$.id', '$.items[*].at'] })
  })

  it('drops anything that is not a list of patterns instead of throwing', () => {
    expect(parseIgnored(null)).toEqual({})
    expect(parseIgnored('not json')).toEqual({})
    expect(parseIgnored('[1,2]')).toEqual({})
    expect(parseIgnored('{"n":"$.id","m":[1,"nonsense","$.ok"],"k":[]}')).toEqual({ m: ['$.ok'] })
  })
})

describe('parseSteps', () => {
  it('reads the steps of a path and of a pattern', () => {
    expect(parseSteps("$.a[1]['b c']")).toEqual(['a', 1, 'b c'])
    expect(parseSteps('$.a[*]')).toBeNull()
    expect(parseSteps('$.a[*]', true)).toHaveLength(2)
  })
})
