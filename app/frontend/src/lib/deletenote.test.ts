import { describe, expect, it } from 'vitest'
import { impactNote, namesCapped } from './deletenote'

describe('impactNote', () => {
  it('says nothing when only the chosen step goes and nothing reads it', () => {
    expect(impactNote(1, { steps: 1, readBy: [] })).toBe('')
    expect(impactNote(1, null)).toBe('')
  })
  it('counts the steps inside a container that go too', () => {
    expect(impactNote(1, { steps: 9, readBy: [] })).toBe('8 steps inside them go too.')
    expect(impactNote(1, { steps: 2, readBy: [] })).toBe('1 step inside it goes too.')
  })
  it('names the steps that read the result', () => {
    expect(impactNote(1, { steps: 1, readBy: ['use'] })).toBe('use reads its result and will then read nothing.')
    expect(impactNote(2, { steps: 2, readBy: ['a', 'b'] })).toBe('a, b read their result and will then read nothing.')
  })
})

describe('namesCapped', () => {
  it('lists a short list in full and caps a long one with a count', () => {
    const many = Array.from({ length: 12 }, (_, i) => `s${i + 1}`)

    expect(namesCapped(['a', 'b'])).toBe('a, b')
    expect(namesCapped(many)).toBe('s1, s2, s3, s4, s5, s6, s7, s8 and 4 more')
  })
  it('keeps the capped list in the question about readers', () => {
    expect(impactNote(1, { steps: 1, readBy: Array.from({ length: 10 }, (_, i) => `r${i}`) })).toContain('r7 and 2 more read its result')
  })
})
