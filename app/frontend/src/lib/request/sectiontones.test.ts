import { describe, expect, it } from 'vitest'
import { sectionTone } from './sectiontones'

describe('sectionTone', () => {
  it('gives the sections people fill in a label colour, and the same one for their twins in other kinds of request', () => {
    expect(sectionTone('Headers')).toBe('var(--ic-blue)')
    expect(sectionTone('Body')).toBe(sectionTone('Message'))
    expect(sectionTone('Body')).toBe(sectionTone('Query'))
    expect(sectionTone('Params')).toBe(sectionTone('Values'))
    expect(sectionTone('Auth')).toBe(sectionTone('Credentials'))
  })

  it('gives every section a request can have a colour, and only a name that is not a section none', () => {
    const all = ['Params', 'Headers', 'Body', 'Auth', 'Extract', 'Assert', 'Trace', 'Outcomes', 'Variables', 'Settings', 'Hooks', 'Schema', 'Docs', 'Code', 'Examples', 'Used by', 'Cookies',
      'Message', 'Receive', 'Proto', 'Binding', 'Query', 'Values', 'Credentials', 'Connection']
    for (const s of all) expect(sectionTone(s), s).toBeTruthy()
    expect(sectionTone('Nonsense')).toBeUndefined()
  })

  it('shares a hue by family: what runs and links to the request is purple, how it connects is pink', () => {
    expect(sectionTone('Hooks')).toBe(sectionTone('Extract'))
    expect(sectionTone('Settings')).toBe(sectionTone('Connection'))
    expect(sectionTone('Receive')).toBe(sectionTone('Message'))
  })

  it('uses the spectrum of the loader and never red, which means fail', () => {
    for (const s of ['Params', 'Values', 'Headers', 'Assert', 'Body', 'Message', 'Query', 'Auth', 'Credentials', 'Connection', 'Extract', 'Variables', 'Docs', 'Trace', 'Code', 'Receive', 'Schema', 'Proto', 'Examples', 'Binding', 'Settings', 'Cookies', 'Hooks', 'Outcomes', 'Used by']) {
      expect(sectionTone(s)).toMatch(/^var\(--ic-(blue|sky|teal|green|amber|pink|purple)\)$/)
    }
  })
})
