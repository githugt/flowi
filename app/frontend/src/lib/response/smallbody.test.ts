import { describe, expect, it } from 'vitest'
import { SMALL_BODY, isSmallBody } from './smallbody'
import tree from '../../components/code/JsonNode.svelte?raw'
import pane from '../../components/response/ResponsePane.svelte?raw'

describe('a small response body', () => {
  // Before: an 80 byte response showed `0: {2 keys}` and had to be clicked open to be read.
  it('is one whose JSON text is short', () => {
    expect(isSmallBody({ items: [{ id: 'o-1' }] })).toBe(true)
    expect(isSmallBody({ text: 'x'.repeat(SMALL_BODY) })).toBe(false)
    expect(isSmallBody(undefined)).toBe(false)
  })

  it('starts with every branch open', () => {
    expect(tree).toContain('folds[path] ?? all ?? (deep || depth < 2 || inside > 0)')
    expect(tree).toContain('{all} {deep}')
    expect(pane).toContain('deep={smallBody}')
  })

  // Before: "2 headers" was a line above the body that unfolded into a table and pushed the body down.
  it('has its headers in a tab beside the body', () => {
    expect(pane).toContain('<Tabs label="Response part"')
    expect(pane).toContain("{ id: 'headers', label: 'Headers'")
    expect(pane).toContain('<div class="body sheet"><Parts parts={headerTables}')
    expect(pane.indexOf('class="viewbar"')).toBeGreaterThan(pane.indexOf('</header>'))
  })
})
