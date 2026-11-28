import { describe, expect, it } from 'vitest'
import { checkEnvs, checkUnknownQuestion, checkWritesQuestion, envText, protectedAmong } from './checkgate'

describe('checkEnvs', () => {
  it('should use the picked environments, or the one chosen at the top when none is picked', () => {
    // Before: a matrix without an environment dimension ran in the default environment, not the chosen one.
    expect(checkEnvs(['a', 'b'], 'top')).toEqual(['a', 'b'])
    expect(checkEnvs([], 'top')).toEqual(['top'])
  })
})

describe('protectedAmong', () => {
  it('should keep the protected ones and ignore an empty name', () => {
    expect(protectedAmong(['dev', 'prod', ''], ['prod'])).toEqual(['prod'])
  })
})

describe('checkWritesQuestion', () => {
  it('should name the steps and say how many times the check runs them', () => {
    const q = checkWritesQuestion(['prod'], ['POST /users', 'DELETE /users/1'], '12 times')

    expect(q).toBe('prod is a protected environment. This flow changes data in 2 steps, and this check runs it 12 times:\n• POST /users\n• DELETE /users/1')
  })
  it('should say "and N more" past the first few, and name several environments', () => {
    const lines = Array.from({ length: 9 }, (_, i) => `step ${i}`)

    const q = checkWritesQuestion(['a', 'b'], lines, 'once')

    expect(q.startsWith('a, b are protected environments.')).toBe(true)
    expect(q.endsWith('and 3 more')).toBe(true)
  })
})

describe('checkUnknownQuestion', () => {
  it('should ask all the same when the writes could not be read', () => {
    expect(checkUnknownQuestion(['prod'])).toContain('could not be checked')
  })
})

describe('envText', () => {
  it('should say which environment the check runs in', () => {
    expect(envText(['top'], 'top', false)).toBe('top (the environment chosen at the top)')
    expect(envText([''], '', false)).toContain('default environment')
    expect(envText(['a', 'b'], 'top', true)).toBe('each of a, b')
    expect(envText(['a'], 'top', true)).toBe('a')
  })
})
