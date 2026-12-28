import { describe, expect, it } from 'vitest'

describe('An icon beside the label of a button', () => {
  it('should be centred on the words, not left on the baseline', async () => {
    // Before: the globe of Connections sat on the text's baseline, so it rode about two pixels above the word.
    const button = (await import('./Button.svelte?raw')).default as string

    expect(button).toContain('button :global(svg.ic) { vertical-align: middle; position: relative; top: -0.15em; }')
  })
})
