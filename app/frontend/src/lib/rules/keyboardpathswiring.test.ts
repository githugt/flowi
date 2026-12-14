import { describe, expect, it } from 'vitest'
import editor from '../../components/request/RequestEditor.svelte?raw'
import response from '../../components/response/ResponsePane.svelte?raw'

// The keyboard paths of the request window (v0.9 review item 38). The pure key reading is in editorkeys.test.ts; these
// check the components use it.
describe('keyboard paths', () => {
  it('should let the arrow keys move between the section tabs, with one tab stop', () => {
    expect(editor).toContain('onkeydown={sectionKeys}')
    expect(editor).toContain('tabindex={section === sec ? 0 : -1}')
  })

  it('should answer the address, section and pane keys in the editor', () => {
    expect(editor).toContain('editorKeyAction(e)')
    expect(editor).toContain("'.url input, .url2 input'")
  })

  it('should send Ctrl+F in the response to the body search box only while the response has focus', () => {
    expect(response).toContain('isFindKey(e)')
    expect(response).toContain('paneEl?.contains(document.activeElement)')
  })
})
