import { describe, expect, it } from 'vitest'
import editor from '../../components/code/CodeEditor.svelte?raw'
import area from '../../components/code/CodeArea.svelte?raw'
import request from '../../components/request/RequestEditor.svelte?raw'
import pane from '../../components/response/ResponsePane.svelte?raw'

// Before: the body box had no wrapping and no {{ completion, a name that names nothing looked like any other, and a tab
// switch remounted the editor and the response pane with their undo, search and scroll gone.
describe('the body editor', () => {
  it('Given a {{ Then the editor completes from what Go suggests and underlines unknown names', () => {
    expect(editor).toContain('EditorState.languageData.of(() => [{ autocomplete: complete }])')
    expect(editor).toContain("sp.part === 'unknown-variable'")
    expect(request).toContain('suggest={(t, c) => RequestService.Suggest(node, t, c)')
    expect(request).toContain('spans={(t) => RequestService.TemplateSpans(node, t)')
  })
  it('Given a long line Then it wraps unless the person turned that off', () => {
    expect(request).toContain('wrap={bodyWrap.on}')
    expect(request).toContain('<Toggle checked={bodyWrap.on} onchange={setBodyWrap}')
    expect(editor).toContain('wrapping.of(wrap ? EditorView.lineWrapping : [])')
    expect(area).toContain('{wrap}')
  })
  it('Given a tab switch Then the undo history and the response pane come back as they were', () => {
    expect(editor).toContain('historyField')
    expect(request).toContain('keep={`${node}:body`}')
    expect(pane).toContain('const kept = untrack(() => nodeUi(view.node))')
    expect(pane).toContain('setNodeUi(view.node, { respTab: tab')
  })
})
