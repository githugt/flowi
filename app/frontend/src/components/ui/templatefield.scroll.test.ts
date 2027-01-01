import { describe, expect, it } from 'vitest'
import field from './TemplateField.svelte?raw'

describe('the coloured text of a template field', () => {
  // Before: the layer that cuts the text off was itself moved with the scroll, so a long value in a narrow field
  // drew over the field to its left.
  it('moves the text inside a layer that stays put', () => {
    expect(field).toMatch(/class="hl"[^>]*aria-hidden="true"><span class="run" style:transform=/)
  })
})
