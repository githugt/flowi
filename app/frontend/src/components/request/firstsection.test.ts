import { describe, expect, it } from 'vitest'
import editor from './RequestEditor.svelte?raw'

// Before: a request opened on the first tab of its row, Params, even for a POST that is all body.
describe('the section a request opens on', () => {
  it('Given nothing chosen Then it opens on the section Go names, and the first tab only when that is not offered', () => {
    expect(editor).toContain('sections.includes(view.sections.first) ? view.sections.first : sections[0]')
  })
  it('Given the sections are tabs again Then the row is a tablist with one stop', () => {
    expect(editor).toContain('role="tablist" aria-label="Request sections"')
    expect(editor).not.toContain('class="phead"')
  })
})
