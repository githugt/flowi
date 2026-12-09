import { describe, expect, it } from 'vitest'
import pane from '../ResponsePane.svelte?raw'

describe('the response header', () => {
  // Before: an earlier response was reachable only through the footer's history.
  it('Given several sends of the request Then a picker with arrows steps through them', () => {
    expect(pane).toContain('aria-label="Responses of this request"')
    expect(pane).toContain('aria-label="Older response"')
    expect(pane).toContain('aria-label="Newer response"')
    expect(pane).toContain('RequestService.ShowExchange(view.node, e.id)')
  })
  // Before: the header was a row of eight equal buttons.
  it('Given a response Then the rarer actions are one menu and the format switch sits by the body', () => {
    expect(pane).toContain('label="Actions on this response"')
    for (const label of ['Pin as example…', 'Save body…', 'Compare with previous', 'Copy for a bug report', 'Copy as CSV'])
      expect(pane).toContain(`label: '${label}'`)
    expect(pane).toMatch(/<header>[\s\S]*<\/header>/)
    const header = pane.slice(pane.indexOf('<header>'), pane.indexOf('</header>'))
    expect(header).not.toContain('label="Body format"')
    expect(header).not.toContain('<Select')
    expect(pane.indexOf('<Segmented label="Body format"')).toBeGreaterThan(pane.indexOf('class="viewbar"'))
  })
})
