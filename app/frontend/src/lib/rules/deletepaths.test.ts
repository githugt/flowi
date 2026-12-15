import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { menuItemForKey } from '$lib/keys/typeahead'
import treeItem from '../../components/shell/TreeItem.svelte?raw'
import sidebar from '../../components/shell/Sidebar.svelte?raw'
import appSrc from '../../App.svelte?raw'
import tabs from '../../components/ui/Tabs.svelte?raw'
import palette from '../../components/shell/CommandPalette.svelte?raw'
import commands from '$lib/menu/commands?raw'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// Every way to delete a row in the window ends in WorkspaceService.Do('delete', ...): Go moves requests, flows and
// folders to the Trash there (internal/bridge/trash_paths_test.go). These tests pin that the right-click menu, the
// Delete key and the tab's menu all reach that one call, and that none of them calls anything else that removes.
// Before: nothing said so, and a second delete route could have skipped the Trash without a test failing.

const entries = [
  { label: 'Open', action: 'open' },
  { label: 'Delete…', action: 'delete' },
]

beforeEach(() => {
  fake.reset()
  fake.answer('WorkspaceService.Menu', () => entries)
  fake.answer('WorkspaceService.Inside', () => [])
})

const deletes = () => fake.callsTo('WorkspaceService.Do').filter((c) => c[0] === 'delete')

describe('deleting a row', () => {
  it('should reach Go as one delete action from the right-click menu', async () => {
    const { rowMenu } = await import('$lib/menu/menus')

    const items = await rowMenu('r:A')
    items.find((i) => i.label === 'Delete…')?.run()
    await vi.waitFor(() => expect(deletes()).toEqual([['delete', ['r:A'], '', '']]))
  })

  it('should reach the same action from the Delete key', async () => {
    const { rowMenu } = await import('$lib/menu/menus')

    const items = await rowMenu('r:A')
    menuItemForKey(items, 'Delete')?.run()

    await vi.waitFor(() => expect(deletes()).toEqual([['delete', ['r:A'], '', '']]))
  })

  it('should reach the same action from the menu of the editor tab', async () => {
    const { rowDeleter } = await import('$lib/menu/menus')

    const deleter = await rowDeleter('r:A')
    deleter?.run()

    await vi.waitFor(() => expect(deletes()).toEqual([['delete', ['r:A'], '', '']]))
  })

  it('should not call any service method that removes for good, in the tree, the tabs or the palette', async () => {
    // The only deletes of collection items are the one action above (Trash) and the Trash screen's own Delete/Empty.
    const files = { 'TreeItem.svelte': treeItem, 'Sidebar.svelte': sidebar, 'App.svelte': appSrc, 'Tabs.svelte': tabs, 'CommandPalette.svelte': palette }
    for (const [file, src] of Object.entries(files)) {
      expect(src, file).not.toMatch(/WorkspaceService\.(Delete|Remove)/)
      expect(src, file).not.toMatch(/RequestService\.Delete(Request|Node)\b/)
    }
    expect(commands).not.toMatch(/Service\.(Delete|Remove)/)
  })
})
