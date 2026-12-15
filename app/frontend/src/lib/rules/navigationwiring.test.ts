import { describe, expect, it } from 'vitest'
import menus from '$lib/menu/menus.ts?raw'
import envEditor from '../../components/env/EnvEditor.svelte?raw'
import missing from '../../components/env/MissingBar.svelte?raw'
import collection from '../../components/screens/CollectionScreen.svelte?raw'
import sidebar from '../../components/shell/Sidebar.svelte?raw'
import tree from '../../components/shell/TreeItem.svelte?raw'
import toasts from '../../components/display/Toasts.svelte?raw'
import flowEditor from '../../components/flow/FlowEditor.svelte?raw'
import runMenu from '../../components/run/RunMenu.svelte?raw'

// Navigation, setup and wording (v0.9 review items 40–48). The pure parts have their own tests; these check the
// components use them.
describe('row menus and the selection bar', () => {
  it('should add the window-side entries to a row menu', () => {
    expect(menus).toContain('rowExtras(row')
    expect(menus).toContain("'Use this environment'")
    expect(menus).toContain("'Relocate…'")
    // Before: Relocate… only opened the Collections screen.
    expect(menus).toContain('SystemService.PickFolder(')
    expect(menus).toContain('ManagerService.Relocate(collection, dir)')
    expect(menus).toContain("'Unmount…'")
    expect(menus).toContain("'Show in folder'")
    expect(menus).toContain("'Copy path'")
    expect(menus).toContain("'Rename collection…'")
  })

  it('should put delete, new flow and tags on the bar of marked rows', () => {
    expect(sidebar).toContain('ui.labellingMany')
    expect(sidebar).toContain('/^(Delete|New flow from)/')
  })

  it('should let a flow be dragged into a folder of the flows', () => {
    expect(tree).toContain("node.kind === 'request' || node.kind === 'flow'")
    expect(tree).toContain('row.dataset.drop === wants')
  })
})

describe('using an environment', () => {
  it('should be possible from the editor header and from the missing-variables banner', () => {
    expect(envEditor).toContain('Use this environment')
    expect(missing).toContain('Use {name}')
  })
})

describe('the collection page', () => {
  it('should lead somewhere from its rows', () => {
    expect(collection).toContain('Edit wording…')
    expect(collection).toContain("app.selectEnvironment(e.name)")
    expect(collection).toContain('Edit details…')
  })
})

describe('error codes', () => {
  it('should show the code on a line of its own in a toast', () => {
    expect(toasts).toContain('splitCodes(t.text)')
  })
})

describe('running part of a flow', () => {
  it('should be possible from a step\'s menu, after a check of the results it reads', () => {
    expect(flowEditor).toContain('Run from here')
    expect(flowEditor).toContain('Run until here')
    expect(flowEditor).toContain('Run only this step')
    expect(runMenu).toContain('FlowService.PartProblems(node, scope)')
  })
})
