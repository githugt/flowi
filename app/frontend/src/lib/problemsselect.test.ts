import { describe, expect, it } from 'vitest'
import footer from '../Footer.svelte?raw'

describe('the Problems tab', () => {
  it('should show each problem as selectable text, opened by a click that selected nothing or by its Open button', () => {
    // Before: a row was one button, and the text of a button cannot be selected or copied.
    expect(footer).toContain('<div class="prob" class:go={!!p.node}')
    expect(footer).toContain("!window.getSelection()?.toString() && openNode(p.node)")
    expect(footer).toContain('title="Open where the problem is"')
  })
})
