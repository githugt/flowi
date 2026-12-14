import { describe, expect, it } from 'vitest'
import { outcomeNameProblem } from './outcomename'

describe('outcomeNameProblem', () => {
  it('accepts spaces, dots and letters of any script inside a name', () => {
    // Before: "not found" and "v1.2 missing" were refused.
    for (const name of ['ok', 'not found', 'v1.2 missing', 'server_down', 'Ünï']) expect(outcomeNameProblem(name), name).toBe('')
  })

  it('says what is wrong with the rest', () => {
    expect(outcomeNameProblem('')).toBe('Give it a name')
    expect(outcomeNameProblem(' lead')).toMatch(/space/)
    expect(outcomeNameProblem('trail ')).toMatch(/space/)
    expect(outcomeNameProblem('-x')).toMatch(/start with -/)
    expect(outcomeNameProblem('a:b')).toMatch(/colon/)
    expect(outcomeNameProblem('a\tb')).toMatch(/control/)
  })
})
