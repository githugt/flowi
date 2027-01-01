import { describe, expect, it } from 'vitest'
import rail from './Rail.svelte?raw'
import toasts from '../display/Toasts.svelte?raw'
import footer from './Footer.svelte?raw'

describe('the folded rail in a short window', () => {
  it('Given the bottom panel is open Then the rail scrolls rather than run over the panel', () => {
    // Before: the Settings icon sat over the panel's tabs at 900 px high.
    expect(rail).toMatch(/\.rail \{[^}]*overflow-y: auto/)
  })
})

describe('the toasts', () => {
  it('Given a toast Then it sits above the footer, in the middle, clear of the zoom controls at the right', () => {
    // Before: bottom 16px, right 16px: over the footer's tabs and the canvas's zoom bar.
    // --dock-h is a flow's run dock: a toast covered its past runs.
    expect(toasts).toContain('bottom: calc(var(--footer-h, 0px) + var(--dock-h, 0px) + 16px)')
    expect(toasts).toContain('left: 50%')
    expect(toasts).not.toContain('right: 16px')
    expect(footer).toContain("'--footer-h'")
  })
})
