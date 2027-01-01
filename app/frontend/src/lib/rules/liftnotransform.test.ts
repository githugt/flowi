import { describe, expect, it } from 'vitest'

// The test runner leaves a ?raw CSS import empty, so the file is read from disk.
// @ts-ignore
const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }
const css = readFileSync(new URL('../../toolkit.css', import.meta.url), 'utf8')

describe('the lift of a tool card', () => {
  // Before: a dropdown in a hovered card opened far from its button: a transform makes the card the containing block of
  // the menu, which is placed with window coordinates.
  it('is not a transform', () => {
    const rules = css.split('\n').filter((l: string) => l.startsWith('.tk .lift'))

    expect(rules.length).toBeGreaterThan(0)
    for (const rule of rules) expect(rule).not.toMatch(/transform|translate:/)
  })
})
