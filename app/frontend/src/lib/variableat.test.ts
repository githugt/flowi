import { describe, expect, it } from 'vitest'
import { isShowVariableKey, variableAt } from './variableat'

const key = (over: Partial<Parameters<typeof isShowVariableKey>[0]> = {}) => ({ key: 'Enter', altKey: true, ctrlKey: false, metaKey: false, shiftKey: false, ...over })

describe('variableAt', () => {
  // Before: a {{variable}} could be opened only with the mouse, so nothing said which variable a caret was in.
  it('finds the variable the caret is inside, with its expression and place', () => {
    const text = 'GET {{env.base_url}}/users/{{ id }}'

    expect(variableAt(text, 10)).toEqual({ expr: 'env.base_url', from: 4, to: 20 })
    expect(variableAt(text, 32)).toEqual({ expr: 'id', from: 27, to: 35 })
  })

  it('counts the caret just before the braces and just after them as in', () => {
    const text = 'a{{x}}b'

    expect(variableAt(text, 1)?.expr).toBe('x')
    expect(variableAt(text, 6)?.expr).toBe('x')
  })

  it('finds nothing outside a variable, in an unclosed one or in an empty one', () => {
    expect(variableAt('plain text', 3)).toBeNull()
    expect(variableAt('{{unclosed', 4)).toBeNull()
    expect(variableAt('{{}}', 2)).toBeNull()
    expect(variableAt('a{{x}} and b', 10)).toBeNull()
  })

  it('takes the first of two variables that touch', () => {
    expect(variableAt('{{a}}{{b}}', 5)?.expr).toBe('a')
    expect(variableAt('{{a}}{{b}}', 6)?.expr).toBe('b')
  })
})

describe('isShowVariableKey', () => {
  it('is Alt+Enter and nothing else', () => {
    expect(isShowVariableKey(key())).toBe(true)
    expect(isShowVariableKey(key({ altKey: false }))).toBe(false)
    expect(isShowVariableKey(key({ ctrlKey: true }))).toBe(false)
    expect(isShowVariableKey(key({ metaKey: true }))).toBe(false)
    expect(isShowVariableKey(key({ shiftKey: true }))).toBe(false)
    expect(isShowVariableKey(key({ key: 'a' }))).toBe(false)
  })

  it('is not an Enter that confirms an input method conversion', () => {
    expect(isShowVariableKey(key({ isComposing: true }))).toBe(false)
    expect(isShowVariableKey(key({ keyCode: 229 }))).toBe(false)
  })
})
