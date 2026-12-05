import { describe, expect, it } from 'vitest'
import request from '../RequestEditor.svelte?raw'
import preview from '../AuthPreview.svelte?raw'

describe('Auth preview wiring', () => {
  it('should draw the lines and the note Go made in the request editor, and not make a sentence of its own', () => {
    // Before: the Auth section built its sentence in TypeScript (authSummary) and repeated the engine's defaults.
    expect(request).toContain('<AuthPreview preview={view.auth.preview} />')
    expect(request).not.toContain('authSummary')
  })

  it('should draw nothing when there are no lines and no note', () => {
    expect(preview).toContain('preview.lines.length || preview.note')
  })
})

import fields from '../AuthFields.svelte?raw'

describe('Auth fields menus', () => {
  it('should keep a menu out of a label, so picking an option closes it', () => {
    // Before: the "in" picker sat inside a <label>; the click on an option reached it and opened the menu again.
    expect(fields).not.toMatch(/<Field[^>]*>\s*<Dropdown/)
    expect(fields).toContain('class="choice"')
  })
})
