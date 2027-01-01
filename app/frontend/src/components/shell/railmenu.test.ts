import { describe, expect, it } from 'vitest'
import rail from './Rail.svelte?raw'

// Before: right-clicking a row of the floating sidebar opened the menu and closed the sidebar under it, because the
// menu is drawn by the window and the pointer moving onto it counted as leaving the panel.
describe('the floating sidebar under a context menu', () => {
  it('Given a menu is open Then leaving the panel does not close it', () => {
    expect(rail).toContain('if (e.buttons || typing() || ui.menu) return')
  })
  it('Given a menu is open Then a press on it is not a press outside', () => {
    expect(rail).toContain('if (peek && !ui.menu && !wrap?.contains(e.target as Node)) peek = false')
  })
  it('Given the menu closes Then the panel goes unless the pointer is over it', () => {
    expect(rail).toContain("!wrap?.matches(':hover')")
  })
})
