import { describe, expect, it } from 'vitest'
// @ts-ignore
import dropdown from './Dropdown.svelte?raw'

describe('the Dropdown and a separator in its options', () => {
  // A separator's value is '' like "nothing picked": taken for the choice, it emptied the More button and put a tick column in the menu.
  it('never takes a separator for the chosen option', () => {
    expect(dropdown).toContain('options.find((o) => !o.separator && o.value === value)')
  })
})
