import { describe, expect, it } from 'vitest'
import { removalNote, switchNote } from './workspacetext'
// @ts-ignore
import dialog from '../../components/dialogs/WorkspacesDialog.svelte?raw'
// @ts-ignore
import sidebar from '../../components/shell/Sidebar.svelte?raw'

describe('workspace words', () => {
  it('says what a switch does to unsaved work, before it is done', () => {
    const note = switchNote('Client work')
    expect(note).toContain('Flowi restarts to open Client work')
    expect(note).toContain('kept as drafts')
    expect(note).toContain('environment changes that are not saved are lost')
  })

  it('says whether the folder stayed, went to the trash, or was erased for want of one', () => {
    expect(removalNote('A', false, false)).toContain('still on the disk')
    expect(removalNote('A', true, true)).toContain('in the trash')
    expect(removalNote('A', true, false)).toContain('no trash')
  })
})

describe('the workspace controls', () => {
  // Before: the menu could only rename the one workspace.
  it('lists the workspaces in the sidebar menu, with New and Manage, and switches through one question', () => {
    expect(sidebar).toContain('WorkspaceListService.List()')
    expect(sidebar).toContain("label: 'New workspace…', onselect: () => newWorkspace()")
    expect(sidebar).toContain("label: 'Manage workspaces…'")
    expect(sidebar).toContain('confirmSwitch(w)')
  })

  it('removes without the files unless the tick is on, and cannot remove the open workspace', () => {
    expect(dialog).toContain('let withFiles = $state(false)')
    expect(dialog).toContain('WorkspaceListService.Remove(w.name, withFiles)')
    expect(dialog).toContain('disabled={busy || w.open}')
    expect(dialog).toContain('Also delete its files')
  })
})
