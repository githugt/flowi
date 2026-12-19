import { describe, expect, it } from 'vitest'
import help from './ExprHelp.svelte?raw'
import popover from '../ui/Popover.svelte?raw'

describe('the expression help', () => {
  it('copies a name or an example when its chip is clicked, and says so on the chip', () => {
    // Before: the rows were read-only text; a name had to be selected by hand. Then the "Copy" tooltip covered the words under it.
    expect(help).toContain('onclick={() => take(key, text)}')
    expect(help).toContain('copy(text, text, \'\', true)')
    expect(help).toContain('{#if copied === key}<span class="said">')
    expect(help).not.toMatch(/<Button[^>]*title=\{`Copy/)
  })

  it('moves focus into itself (the search box) and gives it back to the ? on Escape', () => {
    expect(help).toContain('<Popover')
    expect(help).toContain('searchEl?.focus()')
    expect(help).toContain('opener?.focus()')
    expect(help).toContain('onclose={close}')
  })

  it('opens beside the field, on the side of the window the ? is not on, and stays open while the page is used', () => {
    // Before: it opened under the ? over the field it was about and closed at the first press elsewhere.
    expect(help).toContain('window.innerWidth - WIDTH - 12 : 12')
    expect(popover).toContain('modeless')
    expect(popover).toContain('{#if !modeless}<div class="layer"')
  })

  it('docks only when a field to write in is after the ?, and opens under the ? as a popover when there is none', () => {
    // Before: it was always docked, so an empty list with only an Add button had its help on the far side for nothing.
    expect(help).toContain("import { fieldBelow } from '$lib/expr/fieldnear'")
    expect(help).toContain('window.innerWidth >= ROOMY && fieldBelow(from)')
    expect(help).toContain('<Popover modeless={docked}')
    expect(help).toContain(': { x: r.left, y: r.bottom }')
  })

  it('closes the panel before it when another is opened', () => {
    expect(help).toContain('shut?.()')
    expect(help).toContain('shut = mine')
  })

  it('has a search box over all three lists, and Escape in it clears the words before it closes the panel', () => {
    expect(help).toContain('<SearchField')
    expect(help).toContain('searchHelp(help, query)')
    expect(help).toMatch(/e\.key === 'Escape' && query/)
  })
})
