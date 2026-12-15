import { describe, expect, it } from 'vitest'
import app from '../../App.svelte?raw'
import editor from '../../components/request/RequestEditor.svelte?raw'
import footer from '../../components/shell/Footer.svelte?raw'
import settings from '../../components/screens/SettingsScreen.svelte?raw'

describe('the window frame', () => {
  it('lays the work on a rounded surface over one background', () => {
    // Before: sidebar, tab strip, editor and footer were near-identical greys split by hairlines.
    // Now the frame has a soft glow of the theme's accent behind it, and the sidebar and the work are cards on it (--r-xl).
    expect(app).toMatch(/\.shell \{[^}]*radial-gradient[^}]*var\(--chrome\)/)
    expect(app).toMatch(/\.body \{[^}]*margin: 0 var\(--sp-2\) var\(--sp-2\) var\(--sp-1\)[^}]*border-radius: var\(--r-xl\)/)
    expect(app).toMatch(/\.tab\.active \{[^}]*background: var\(--bg\)[^}]*box-shadow: var\(--shadow-soft\)/)
  })

  it('shows a tab its close button when it is open, pointed at or holding the keyboard', () => {
    // Before: every tab drew its own cross.
    expect(app).toMatch(/\.tab \.x \{[^}]*opacity: 0/)
    expect(app).toContain('.tab.active .x, .tab:hover .x, .tab:focus-within .x { opacity: 1; }')
  })

  it('draws the request section icons without a button fill', () => {
    // Before: the platform's button fill made eight boxes of the row.
    expect(editor).toMatch(/\.tab \{[^}]*background: none/)
  })

  it('gives the build number in About and not in the footer or in Settings', () => {
    // Before: "Flowi v…" was in the footer of every screen.
    expect(footer).not.toContain('Flowi v{')
    expect(settings).not.toContain('Flowi v{version}')
    expect(settings).toContain('>About Flowi<')
  })
})
