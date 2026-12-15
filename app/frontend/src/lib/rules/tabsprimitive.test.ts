import { describe, expect, it } from 'vitest'
import tabs from '../../components/ui/Tabs.svelte?raw'
import footer from '../../components/shell/Footer.svelte?raw'
const users = import.meta.glob(['../../components/flow/CodeView.svelte', '../../components/ui/PanelTabs.svelte', '../../components/response/ResponsePane.svelte'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>

describe('Tabs', () => {
  it('is a tablist with one tab stop, arrow keys, and a bare mode for a bar that sits in a row of its own', () => {
    expect(tabs).toContain('role="tablist"')
    expect(tabs).toContain('role="tab"')
    expect(tabs).toContain('tabKeyTarget')
    expect(tabs).toContain('bare')
    expect(tabs).toContain('after?: Snippet<[TabItem]>')
  })

  it('paints a count of errors as a failure, from the token', () => {
    expect(tabs).toContain("tone?: 'fail'")
    // Before: a solid red badge, the loudest thing in the footer.
    expect(tabs).toContain('.count.fail { background: var(--fail-t); color: var(--fail-text);')
  })

  it('is what the flow text, the bottom panel and the response pane use for their tabs', () => {
    // Before: each wrote its own buttons with `class:on` or `class:active`, its own underline and badge, and no tab
    // role or arrow keys.
    expect(Object.keys(users)).toHaveLength(3)
    for (const [path, text] of Object.entries(users)) {
      expect(text, path).toContain('<Tabs')
      expect(text, path).not.toContain('class:active={tab ===')
      expect(text, path).not.toMatch(/\.tabs\s/)
    }
  })

  it('keeps the bottom panel\'s trailing actions outside the tablist', () => {
    // The Refresh and Clear buttons and the version and location are not tabs: they sit beside the Tabs, not in it.
    // Before: the Footer drew the Tabs itself; PanelTabs draws them (and the menu of the ones that do not fit) and the Footer places it.
    const tabs = Object.entries(users).find(([p]) => p.endsWith('PanelTabs.svelte'))![1]
    expect(tabs).toContain('<Tabs {label} size="sm" bare')
    // The Find field is not one of the tabs: it sits at the right, in the group with where you are.
    expect(footer).toMatch(/<PanelTabs[\s\S]*?\/>(\{\/if\})?\s*<div class="rest"/)
    expect(footer).toMatch(/<div class="rest"[^>]*>\s*\{#if open === 'problems'\}/)
  })
})
