import { describe, expect, it } from 'vitest'

describe('The chain builder button beside the address', () => {
  it('should be the light bulb, a suggestion, and not the flow mark', async () => {
    // Before: it was the flow icon, the same mark as every flow, which did not say that Flowi works the chain out for you.
    const editor = (await import('./RequestEditor.svelte?raw')).default as string
    const commands = (await import('../../lib/menu/commands.ts?raw')).default as string

    expect(editor).toContain('<IconButton icon="bulb" size="md" label="Build a flow that reaches this request…"')
    expect(commands).toContain("'Build a flow that reaches a request…', '', 'bulb'")
  })
})
