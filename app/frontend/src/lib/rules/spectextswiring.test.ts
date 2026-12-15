import { describe, expect, it } from 'vitest'
import dialog from '../../components/dialogs/SpecTextDialog.svelte?raw'
import page from '../../components/screens/CollectionScreen.svelte?raw'

describe('Edit texts dialog wiring', () => {
  it('should save each changed text by item and field, then read the page again', () => {
    // Before: the page could only show a kept description; its texts were edited in a file by hand.
    expect(dialog).toContain('CollectionService.SetSpecText(collection, spec.name, c.item, c.field, c.value)')
    expect(page).toContain('<SpecTextDialog collection={id} spec={texting}')
    expect(page).toContain('onsaved={() => void reload()}')
  })
})
