import { describe, expect, it } from 'vitest'
import card from './StepCard.svelte?raw'
import field from './NoteField.svelte?raw'

describe('the note over a step', () => {
  it('should sit in the middle of the card, with its remove button beside it', () => {
    // Before: the note started at the card's left edge (x = 10), whatever its length.
    expect(card).toContain('{@const pillX = (w - pillW) / 2}')
    expect(card).toContain('<text x={w / 2} y={userNoteY + 17} text-anchor="middle">')
    expect(card).toContain('cx={pillX + pillW + 4}')
  })

  it('should be typed in the middle too, so it does not jump when it is kept', () => {
    expect(card).toContain('label="Note above the step" centred')
    expect(field).toContain('.field.centred { text-align: center; }')
  })
})
