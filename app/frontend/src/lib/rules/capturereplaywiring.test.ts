import { describe, expect, it } from 'vitest'

describe('Replay from a capture file', () => {
  it('opens from the row of a recording in the collection page and closes with the dialog', async () => {
    // Before: a saved recording could only be sent again with `flowi stream replay`; the window had no way to ask for it.
    const page = (await import('../../components/screens/CollectionScreen.svelte?raw')).default as string

    expect(page).toContain('{#if f.capture && f.state === \'found\'}<Button small')
    expect(page).toContain('CollectionService.ReplayOpen(id, file)')
    expect(page).toContain('<CaptureSendDialog capture={replay} sender={fileSender(replaying)} onclose={closeReplay} />')
    expect(page).toContain('CollectionService.ReplayClose(replaying)')
    expect(page.indexOf('Send to…')).toBeGreaterThan(page.indexOf("tab === 'uses'"))
  })

  it('follows the capture event before it asks Go to open the file, so the first reading is not missed', async () => {
    // Before: the dialog stayed on "Reading the file…" for ever, because the event that said the file was read came before the answer.
    const page = (await import('../../components/screens/CollectionScreen.svelte?raw')).default as string

    expect(page.indexOf('captures.start()')).toBeGreaterThan(-1)
    expect(page.indexOf('captures.start()')).toBeLessThan(page.indexOf('CollectionService.ReplayOpen(id, file)'))
  })

  it('leaves what a capture file is, and what may be sent, to Go', async () => {
    const page = (await import('../../components/screens/CollectionScreen.svelte?raw')).default as string

    expect(page).not.toMatch(/\.csv\b|startsWith\(['"]captures\//)
  })
})
