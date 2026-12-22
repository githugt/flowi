import { describe, expect, it } from 'vitest'

describe('the Runs tab baseline', () => {
  it('should offer to compare a failed latest run with the last passed one, which Go picks', async () => {
    // Before: the comparison opened by itself under the list, and what it was about had to be read from a table.
    const src = (await import('./RunsTab.svelte?raw')).default as string

    expect(src).toContain('{#if failing.lastPassed >= 0}')
    expect(src).toContain('compare(runs[failing.lastPassed].id, failing.runId)')
    expect(src).toContain('What changed')
  })
})
