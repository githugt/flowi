import { describe, expect, it } from 'vitest'
import pane from './ResponsePane.svelte?raw'
import sent from './SentView.svelte?raw'

describe('the Request sent tab', () => {
  it('Given the response pane When the sent tab is shown Then SentView draws it, told the kind of request', () => {
    expect(pane).toMatch(/tab === 'sent'\}\s*<SentView parts=\{r\.sent\} kind=\{view\.kind\}/)
  })

  it('Given SentView Then it reuses the response pane’s own pieces: the Parts table, the part Tabs, the format Segmented and the JSON tree', () => {
    for (const piece of ['<Parts parts={[sections.headers]}', 'sheet', '<Tabs', '<Segmented', '<JsonNode', '<CopyButton'])
      expect(sent, piece).toContain(piece)
  })

  it('Given SentView Then a body and the headers each have a search of their own', () => {
    expect(sent).toContain('aria-label="Search the {bodyName.toLowerCase()}"')
    expect(sent).toContain('aria-label="Filter {headerName.toLowerCase()}"')
  })

  it('Given a language Go names that the highlighter lacks (plain, shell) Then it is guessed, not passed on', () => {
    expect(sent).toContain('knownLang(b.lang) ?? guessLang(text)')
  })
})
