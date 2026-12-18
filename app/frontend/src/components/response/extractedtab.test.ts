import { describe, expect, it } from 'vitest'
// @ts-ignore
import pane from './ResponsePane.svelte?raw'

// Before: the extracted values were a table above the Body and Headers tabs, which pushed the body down.
describe('the Extracted part of a response', () => {
  it('is a tab beside the body and the headers, shown only when the request extracted something', () => {
    expect(pane).toContain("...(extractedTables.length ? [{ id: 'extracted', label: 'Extracted', count: extractedCount }] : [])")
    expect(pane).toContain("section === 'extracted' && extractedTables.length > 0")
    expect(pane).toContain('<Parts parts={extractedTables} sheet />')
  })

  it('is not listed again above the body', () => {
    expect(pane).toContain('!extractedTables.includes(p)')
    expect(pane).toContain("received.filter((p) => p.kind === 'table') : [])")
  })
})

// Before: the actions button always had a row of its own, and a narrow strip put the checks on a row of their own.
describe('the rows over the body', () => {
  it('keeps the actions menu at the end of the tab row, and leaves no empty row in its place', () => {
    expect(pane).toContain(`{#if tab === 'received' && r && !noReply}<span class="barend">{@render actionsMenu()}</span>{/if}`)
    expect(pane).toContain('header:not(:has(> *)) { display: none; }')
  })

  it('lets the search field shrink so the body row stays on one line in a narrow pane', () => {
    expect(pane).toContain('.viewbar input { flex: 1 1 0; min-width: 72px;')
  })
})
