import { describe, expect, it } from 'vitest'
import pane from '../../components/response/ResponsePane.svelte?raw'
import overlay from '../../components/overlays/FlowiOverlayEditor.svelte?raw'

describe('pin and overlay delete wiring', () => {
  it('should ask before pinning over an example of the same name', () => {
    // Before: pinning wrote over an example of the same name without a word.
    expect(pane).toContain("RequestService.ExampleTaken(node, '', '', name)")
    expect(pane).toContain('ui.confirm(d.title, d.text, go, d.action)')
  })

  it('should name the flows that use an overlay in the delete confirm', () => {
    expect(overlay).toContain('RequestService.FlowiOverlayUses(node, name)')
    expect(overlay).toContain('overlayDeleteText(name, uses)')
  })
})
