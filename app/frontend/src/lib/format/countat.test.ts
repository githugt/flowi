import { describe, expect, it } from 'vitest'
import { countAt } from './countat'

describe('a time counting up', () => {
  it('keeps the unit and the decimals, and ends on the text as written', () => {
    expect(countAt('142ms', 0.5)).toBe('71ms')
    expect(countAt('1.24 s', 0.5)).toBe('0.62 s')
    expect(countAt('142ms', 1)).toBe('142ms')
  })

  it('leaves a text it cannot read alone', () => {
    expect(countAt('1m2s', 0.5)).toBe('1m2s')
  })
})
