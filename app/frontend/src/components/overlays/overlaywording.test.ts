import { describe, expect, it } from 'vitest'
import editor from '../request/RequestEditor.svelte?raw'
import specDialog from './OverlayDialog.svelte?raw'
import picker from './VersionPicker.svelte?raw'
import scenarioEditor from './FlowiOverlayEditor.svelte?raw'
import scenarioDialog from './FlowiOverlayDialog.svelte?raw'

// Before: the Save menu offered "Save to flowi overlay…" and "Save to spec overlay…" side by side, two things that
// differ in one word. Flowi's request overlays are Scenarios now; OpenAPI Overlays keep their name and left the Save menu.
describe('Scenarios and OpenAPI Overlays', () => {
  const saveMenu = editor.slice(editor.indexOf('const saveItems'), editor.indexOf('function newExtraction'))

  it('Given the Save menu Then it offers scenarios and no OpenAPI Overlay', () => {
    expect(saveMenu).toContain('Save as scenario…')
    expect(saveMenu).not.toMatch(/label: [^,]*(?<![a-zA-Z])[Oo]verlay/)
    expect(saveMenu).not.toMatch(/title: [^,]*(?<![a-zA-Z])[Oo]verlay/)
  })
  it('Given a request from a spec Then the OpenAPI Overlay is written from the spec bar, apart from the Save menu', () => {
    const bar = editor.slice(editor.indexOf('class="bar specbar"'))

    expect(bar).toContain('Write to the OpenAPI Overlay…')
  })
  it('Given the dialog Then its title matches the spec bar button', () => {
    expect(specDialog).toContain('title="Write to the OpenAPI Overlay"')
  })
  it('Given the places that name a request overlay Then they say scenario, never "flowi overlay"', () => {
    for (const src of [editor, picker, scenarioEditor, scenarioDialog]) expect(src).not.toMatch(/[Ff]lowi overlay/)
    expect(scenarioEditor).toContain('title="Scenarios"')
    expect(scenarioDialog).toContain('title="Save as scenario"')
    expect(picker).toContain('Manage scenarios…')
  })
})
