import { describe, expect, it } from 'vitest'
import editor from '../../components/request/RequestEditor.svelte?raw'
import app from '../../App.svelte?raw'
import menus from '$lib/menu/menus?raw'
import move from '$lib/tree/move?raw'
import manager from '../../components/screens/ManagerScreen.svelte?raw'
import sidebar from '../../components/shell/Sidebar.svelte?raw'

describe('destructive actions ask the same question wherever they start', () => {
  it('should not have its own delete in the Save menu, but offer the tree menu\'s in the tab menu', () => {
    // Before: the editor's "Delete this request…" asked a bare "Delete X?" and skipped the in-use warning.
    expect(editor).not.toContain('Delete this request')
    expect(editor).toContain("label: 'Delete this variant…'")
    expect(menus).toContain('export async function rowDeleter')
    expect(app).toContain('await rowDeleter(node)')
    expect(app).toContain('...(deleter ? [{ separator: true, label: \'\', run: () => {} }, deleter] : [])')
  })

  it('should ask before a move that leaves flow steps without their request', () => {
    // Before: MoveInto asked nothing, and the flows then showed "unknown request".
    expect(move).toContain('WorkspaceService.MoveQuestion(ids, into)')
    expect(move).toMatch(/if \(q\.text\) ui\.confirm\(q\.title \|\| 'Move', q\.text, \(\) => void moveNow\(ids, into, move\), q\.action \|\| 'Move'\)/)
  })

  it('should ask what a discarded draft collection takes with it and what runs it', () => {
    // Before: "Delete this collection and everything in it? This cannot be undone." whatever used it.
    expect(manager).toContain('ManagerService.DiscardQuestion(id)')
    expect(manager).not.toContain('Delete this collection and everything in it?')
  })
})

describe('the sidebar', () => {
  it('should offer a first request or flow when a section has no collection to show', () => {
    // Before: "No flows yet." was a dead end.
    expect(sidebar).toContain('WorkspaceService.NewScratchFlow()')
    expect(sidebar).toContain("{s.id === 'flows' ? 'New flow' : 'New request'}")
  })
})
