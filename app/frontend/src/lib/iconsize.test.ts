// SPDX-License-Identifier: AGPL-3.0-or-later
import { describe, expect, it } from 'vitest'
import icon from '../Icon.svelte?raw'

describe('Icon', () => {
  it('always sets width and height attributes, so it keeps its size inside another SVG', () => {
    // Before: a token size (size="md") set only a CSS class. WebKit sizes a nested <svg> by its attributes, so the
    // icons on the canvas cards (an SVG) were drawn as large as the card.
    expect(icon).toContain('width={px} height={px}')
    expect(icon.match(/<svg class=/g)).toHaveLength(1)
  })
})
