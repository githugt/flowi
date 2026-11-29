import { describe, expect, it } from 'vitest'
// @ts-ignore
import severity from '../Severity.svelte?raw'

describe('Severity', () => {
  it('draws a different shape for each level and gives the word to a screen reader', () => {
    expect(severity).toContain("'●'")
    expect(severity).toContain("'▲'")
    expect(severity).toContain("'◆'")
    expect(severity).toContain("word ? 'word' : 'sr-only'")
    expect(severity).toContain("'Note'")
  })
})
