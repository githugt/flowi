import { describe, expect, it } from 'vitest'

describe('the collections screen actions', () => {
  it('should keep what was typed until the action worked', async () => {
    // Before: Mount, Open, Create and the rest cleared their fields at once, so a refusal meant typing it all again.
    const src = (await import('./ManagerScreen.svelte?raw')).default as string

    for (const call of ['ManagerService.Mount(mountDir)', 'ManagerService.OpenArazzo(arazzoRef)', 'ManagerService.OpenBundle(bundleFile)', 'ManagerService.Relocate(c.id, relocate[c.id])', 'ManagerService.SaveDraft(c.id, draftDir[c.id])']) {
      expect(src).toContain(`attempt(`)
      expect(src).toContain(call)
    }
    expect(src).toContain('if (await reported(call, ui.toast, ok)) clear()')
    expect(src).not.toMatch(/\{ ManagerService\.(Mount|OpenArazzo|OpenBundle|NewCollection)\([^)]*\); /)
  })

  // Before: New collection was a dialog inside this screen, so the sidebar's + and the menus had to open the screen first.
  it('should open the shared New collection dialog, which keeps what was typed until the collection was made', async () => {
    const screen = (await import('./ManagerScreen.svelte?raw')).default as string
    const dialog = (await import('../dialogs/NewCollectionDialog.svelte?raw')).default as string

    expect(screen).toContain('ui.newCollection = true')
    expect(screen).not.toContain('<Modal title="New collection"')
    expect(dialog).toContain('ManagerService.NewCollection(name, location)')
    expect(dialog).toContain('{#if ui.newCollection}')
    expect(dialog.indexOf("reported(ManagerService.NewCollection(name, location)")).toBeLessThan(dialog.indexOf("name = location = ''"))
  })
})
