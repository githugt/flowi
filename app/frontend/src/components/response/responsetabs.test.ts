import { describe, expect, it } from 'vitest'
import pane from './ResponsePane.svelte?raw'
import tabs from '../ui/Tabs.svelte?raw'

// Before: every tab of the response panel showed its colour at once (a rainbow of lines beside the answer), and it took the eye from the answer; then
// they were plain. Now each has a colour that shows only while the tab is open, as in the request's sections.
describe('the response panel’s tab colours', () => {
  it('are given to every tab by id', () => {
    expect(pane).toContain('color: responseTabTone(t.id)')
    expect(pane).toMatch(/<Tabs label="Response" bare items=\{toned\}/)
  })

  it('show as the line of the open tab only: a tab behind has no coloured line', () => {
    expect(tabs).toContain('button.toned.on { border-bottom-color: var(--tone); }')
    expect(tabs).not.toMatch(/button\.toned\s*\{/)
    expect(tabs).not.toContain('color-mix(in srgb, var(--tone)')
  })
})
