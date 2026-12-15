import { describe, expect, it } from 'vitest'
import footer from './Footer.svelte?raw'

describe('Footer lists', () => {
  // Before: up to 5000 log lines and every problem row were laid out and painted whether or not they were in view.
  it('lays out only the rows in view, and keys every list', () => {
    expect(footer).toMatch(/\.line, \.prob, \.hrow \{[^}]*content-visibility: auto/)
    expect(footer).toContain('keyRows(app.panels.log')
    expect(footer).toContain('keyRows(app.panels.problems')
    expect(footer).toContain('{#each app.panels.history as h (h.id)}')
  })
})
