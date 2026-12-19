import { describe, expect, it } from 'vitest'
import footer from './Footer.svelte?raw'
import editor from '../request/RequestEditor.svelte?raw'
import shell from '../../App.svelte?raw'
import sidebar from './Sidebar.svelte?raw'

describe('the footer’s window buttons', () => {
  it('fold the sidebar the way Ctrl+B does, before the Simple | Advanced switch', () => {
    expect(footer).toContain("onclick={() => emit('toggle-sidebar')}")
    expect(footer.indexOf('class="win"')).toBeLessThan(footer.indexOf('class="mode"'))
  })

  it('put the response beside or under the request, for a request in front in Advanced, and never set "auto"', () => {
    expect(footer).toContain('{#if app.advanced && requestInFront}')
    expect(footer).toContain("app.responseStacked ? 'side-by-side' : 'stacked'")
    expect(footer).not.toContain("'auto'")
  })

  it('learn which way it is from the editor in front, not from the setting, which may be auto', () => {
    expect(editor).toContain('if (app.active === node) app.responseStacked = stacked')
  })
})

describe('the sidebar card’s foot', () => {
  it('is rounded by the list, so the last pinned heading (Tools, folded) does not square it off', () => {
    // Before: the pinned headings are square and the card is not clipped, so a folded Tools heading cut the card's lower corners.
    expect(sidebar).toContain('class:last={app.marked.length <= 1}')
    expect(sidebar).toMatch(/\.tree\.last \{[^}]*border-radius: 0 0 calc\(var\(--r-xl\) - 1px\) calc\(var\(--r-xl\) - 1px\)/)
    expect(sidebar).toMatch(/\.selbar \{[^}]*border-radius: 0 0 calc\(var\(--r-xl\) - 1px\)/)
  })
})

describe('no environment', () => {
  it('is drawn with a dashed edge, as a missing value is, and amber where one is wanted', () => {
    expect(shell).toMatch(/\.envsel\.none \{[^}]*border-style: dashed/)
    expect(shell).toMatch(/\.envsel\.wanted \{[^}]*color: var\(--warn\)/)
  })
})
