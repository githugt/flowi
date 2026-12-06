import { describe, expect, it } from 'vitest'
import { RECEIVE_ALL, parseCount, parseReceiveCount, showReceiveCount } from './count'

describe('parseCount', () => {
  it('reads plain digits', () => expect(parseCount('250')).toEqual({ value: 250, error: '' }))
  it('reads an empty field as 0, the default', () => expect(parseCount('  ')).toEqual({ value: 0, error: '' }))
  it('reads grouping with a comma, a dot, a space, a no-break space or an underscore', () => {
    for (const t of ['1,000', '1.000', '1 000', '1 000', '1_000']) expect(parseCount(t).value, t).toBe(1000)
  })
  it('reads full-width digits', () => expect(parseCount('１２３').value).toBe(123))
  it('does not read a decimal as grouping', () => {
    expect(parseCount('1.5').error).toBe('Write a whole number.')
    expect(parseCount('1,50').error).toBe('Write a whole number.')
  })
  it('refuses text instead of making it 0', () => {
    const got = parseCount('abc')
    expect(got.error).not.toBe('')
  })
  it('refuses a negative number', () => expect(parseCount('-5').error).toBe('Write a number of zero or more.'))
  it('refuses a number too large to be exact', () => expect(parseCount('99999999999999999999').error).toBe('That number is too large.'))
})

describe('parseReceiveCount', () => {
  it('reads all, in any case, as keeping every message', () => {
    // Before: a receive could only wait for a number of messages.
    expect(parseReceiveCount('all')).toEqual({ value: RECEIVE_ALL, error: '' })
    expect(parseReceiveCount(' ALL ')).toEqual({ value: RECEIVE_ALL, error: '' })
  })
  it('reads -1, the stored form of all, the same way', () => {
    expect(parseReceiveCount('-1')).toEqual({ value: RECEIVE_ALL, error: '' })
    expect(parseReceiveCount(' -1 ')).toEqual({ value: RECEIVE_ALL, error: '' })
    // Only -1 means all: any other negative number is still refused.
    expect(parseReceiveCount('-2').error).not.toBe('')
  })
  it('reads numbers and the empty default as parseCount does', () => {
    expect(parseReceiveCount('3')).toEqual({ value: 3, error: '' })
    expect(parseReceiveCount('')).toEqual({ value: 0, error: '' })
  })
  it('says what is allowed when the text is neither', () => expect(parseReceiveCount('many').error).toBe('Write a whole number, all or -1.'))
})

describe('showReceiveCount', () => {
  it('writes all for every message, nothing for the default and the number otherwise', () => {
    expect(showReceiveCount(RECEIVE_ALL)).toBe('all')
    expect(showReceiveCount(0)).toBe('')
    expect(showReceiveCount(7)).toBe('7')
  })
})
