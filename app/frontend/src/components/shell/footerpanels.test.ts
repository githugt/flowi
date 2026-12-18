import { describe, expect, it } from 'vitest'
import footer from './Footer.svelte?raw'
import sidebar from './Sidebar.svelte?raw'
import tree from './TreeItem.svelte?raw'
import { EVERYWHERE, TAB_LABEL } from '$lib/footer/footertabs'

// Before: the Advanced footer had five icons (details, run log, problems, response history, activity) in a row, each learned by hovering,
// and the settings gear sat in a strip at the foot of the sidebar card.
describe('the footer’s panels', () => {
  it('are one button while the panel is shut, with the problems on it, and the words of every panel once it is open', () => {
    expect(footer).toContain('<IconButton icon="panel" size="sm" label="Panels"')
    expect(footer).toContain('{#if !open && items}')
    // The tabs carry no icon: all of them are words, as the run inspector and Results always were.
    expect(footer).not.toContain('TAB_ICON')
    expect(footer).toContain('app.advanced ? (open ? tabs : tabs.filter((t) => t.id === \'inspector\' || t.id === \'results\'))')
  })

  it('open on Problems while there are errors, else on the one that was open last, and the same button shuts them', () => {
    expect(footer).toContain("const launchTab = $derived<FooterTab>(errors > 0 ? 'problems' : lastGeneral)")
    expect(footer).toContain('(open ? closeFooterPanel() : openFooterTab(launchTab))')
  })

  it('are five, each with a name to show', () => {
    expect(EVERYWHERE).toHaveLength(5)
    for (const t of EVERYWHERE) expect(TAB_LABEL[t]).toBeTruthy()
  })
})

describe('the settings gear', () => {
  it('is beside the workspace selector, in the head, and no longer in a strip at the foot of the card', () => {
    const head = sidebar.slice(sidebar.indexOf('<div class="head"'), sidebar.indexOf('<div class="sidecard">'))
    expect(head).toContain('{@render workspace()}')
    expect(head).toContain('class="cog"')
    expect(head.indexOf('{@render workspace()}')).toBeLessThan(head.indexOf('class="cog"'))
    expect(sidebar).not.toContain('aria-label="Settings"')
    expect(sidebar).not.toContain('class="rail"')
  })

  it('keeps the card as it was: its border, radius and shadow', () => {
    const card = sidebar.slice(sidebar.indexOf('.sidecard {'), sidebar.indexOf('.head {'))
    expect(card).toContain('border: 1px solid var(--line)')
    expect(card).toContain('border-radius: var(--r-xl)')
    expect(card).toContain('box-shadow: var(--card-shadow)')
  })
})

describe('the sidebar rows’ last-run mark', () => {
  it('is a cross for a run that failed, and nothing for one that passed', () => {
    expect(tree).toContain("{#if result === 'failed'}")
    expect(tree).not.toContain("'✓'")
    expect(tree).not.toContain('The last run passed')
  })
})
