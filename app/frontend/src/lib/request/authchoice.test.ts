import { describe, expect, it } from 'vitest'
import { choiceOf } from './authchoice'
import type { AuthField } from '$lib/app/types'

const inField = (value: string): AuthField => ({ name: 'in', value, secret: false, known: true, options: ['header', 'query', 'cookie'], default: 'header' })

describe('choiceOf', () => {
  it('should offer the places with the empty value named for the default', () => {
    // Before: the API key's "in" was an empty text box that did not say what could go in it.
    const menu = choiceOf(inField(''))

    expect(menu?.map((o) => o.value)).toEqual(['', 'header', 'query', 'cookie'])
    expect(menu?.[0].label).toBe('header (default)')
  })

  it('should keep a value the engine accepts in another letter case as a choice', () => {
    const menu = choiceOf(inField('Query'))

    expect(menu).not.toBeNull()
  })

  it('should stay a text box for a template or a typo, so it can be read and mended', () => {
    const template = choiceOf(inField('{{env.where}}'))
    const typo = choiceOf(inField('body'))

    expect(template).toBeNull()
    expect(typo).toBeNull()
  })

  it('should stay a text box for a parameter that has no list', () => {
    const menu = choiceOf({ name: 'value', value: '', secret: true, known: true, options: [] })
    const none = choiceOf({ name: 'value', value: '', secret: true, known: true, options: undefined })

    expect(menu).toBeNull()
    expect(none).toBeNull()
  })
})
