import { describe, expect, it } from 'vitest'

describe('Publish docs', () => {
  it('opens from the collection page Documents tab and is mounted with the other overlays', async () => {
    // Before: a collection could be written as a docs site only by `flowi export docs`; the window had no way to ask for it.
    const page = (await import('../../components/screens/CollectionScreen.svelte?raw')).default as string
    const overlays = (await import('../../components/overlays/Overlays.svelte?raw')).default as string

    expect(page).toContain('Publish docs…')
    expect(page).toContain('ui.publishDocs = { scope: id }')
    expect(page.indexOf('Publish docs…')).toBeGreaterThan(page.indexOf("tab === 'documents'"))
    expect(overlays).toContain('{#if ui.publishDocs}<PublishDocsDialog ask={ui.publishDocs}')
  })

  it('leaves the folder to Go: the front end holds no rule about which folder is refused', async () => {
    const dialog = (await import('../../components/dialogs/PublishDocsDialog.svelte?raw')).default as string

    expect(dialog).toContain('DocsService.Preview(')
    expect(dialog).toContain('DocsService.Publish(')
    expect(dialog).not.toMatch(/startsWith|includes\('\.\.'\)|\.replace\(/)
  })
})
