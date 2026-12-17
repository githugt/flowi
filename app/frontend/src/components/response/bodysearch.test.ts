import { describe, expect, it } from 'vitest'
import pane from './ResponsePane.svelte?raw'
import parts from './Parts.svelte?raw'
import code from '../code/Code.svelte?raw'
import block from '../code/CodeBlock.svelte?raw'

// Before: a search typed over the Pretty text switched the view to the tree, and Text and Raw had no search at all.
describe('the search of the response body', () => {
  it('Given the Pretty view Then a search does not change the view', () => {
    expect(pane).toContain('const shape = $derived(wanted)')
    expect(pane).not.toContain("&& query ? 'tree'")
  })
  it('Given Pretty, Text or Raw Then the box is there and each marks its matches in the text', () => {
    expect(pane).toContain('{#if tree || prettyShown || xmlTree || textShown}')
    expect(pane).toContain('<Code text={prettyText ?? \'\'} lang="json" {found} at={hitAt} />')
    expect(pane).toContain('<Parts parts={received} findIn={textShown ? codePart : undefined} {found} at={hitAt} />')
    expect(parts).toContain('found={p === findIn ? found : []}')
  })
  it('Given a small and a big text Then both draw the matches and bring the one at into view', () => {
    expect(code).toContain('class="find-hit"')
    expect(code).toContain(".find-current')?.scrollIntoView")
    expect(block).toContain('Decoration.mark({ class: i === e.value.at')
    expect(block).toContain('EditorView.scrollIntoView(found[at].from')
  })
})
