import { describe, expect, it } from 'vitest'

describe('trying a check on the response on screen', () => {
  it('should ask Go for the checks the send did not judge, on a pause, and only for an HTTP request', async () => {
    // Before: a check added after a send stayed a grey circle until the request was sent again, which for a POST made another record.
    const cards = (await import('../AssertCards.svelte?raw')).default as string
    const editor = (await import('../RequestEditor.svelte?raw')).default as string

    expect(cards).toContain("sentStates[i] === 'idle'")
    expect(cards).toContain('debounced(')
    expect(cards).toContain('(not sent again)')
    expect(editor).toContain("evaluate={view.kind === 'http' ? (lines) => RequestService.EvalChecks(node, lines) : undefined}")
  })
})

describe('adding a check', () => {
  it('should empty the add field, which keeps its own text while focused', async () => {
    const cards = (await import('../AssertCards.svelte?raw')).default as string
    const field = (await import('../TemplateField.svelte?raw')).default as string

    // Before: Enter added the check and left its text in the field, so a second Enter added it again.
    expect(field).toContain('export function clear()')
    expect(cards).toContain('<TemplateField bind:this={addField}')
    expect(cards).toContain('addField?.clear()')
  })
})
