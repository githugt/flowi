// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import { deleteNotebook, duplicateNotebook, moveNotebookInto, relocateNotebook, renameNotebook } from './actions'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// What the sidebar's notebook menu does: Go changes the files, and the window keeps its tabs in step with the new name.

const tab = (node: string) => ({ node, id: node, label: node, kind: 'screen' }) as never

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts = []
  app.tabs = []
  app.active = ''
})

describe('relocateNotebook', () => {
  it('Given a notebook with no open tab When it is moved Then Go moves it and nothing else changes', async () => {
    fake.answer('NotebooksService.Move', () => undefined)

    const moved = await relocateNotebook('C1', 'start', 'guides/start')

    expect(moved).toBe(true)
    expect(fake.callsTo('NotebooksService.Move')).toEqual([['C1', 'start', 'guides/start']])
    expect(app.tabs).toHaveLength(0)
  })

  it('Given the notebook is open When it is moved Then its tab is replaced by one under the new name', async () => {
    fake.answer('NotebooksService.Move', () => undefined)
    app.tabs = [tab('notebook:C1/start')]

    await relocateNotebook('C1', 'start', 'guides/start')

    expect(app.tabs.map((t) => t.node)).toEqual(['notebook:C1/guides/start'])
  })

  it('Given the notebook has unsaved changes When it is moved Then it is refused and Go is not asked', async () => {
    // Before: n/a. Edits made under the old name would be left behind by a move.
    app.tabs = [tab('notebook:C1/start')]
    vi.spyOn(app, 'isDirty').mockImplementation((id: string) => id === 'notebook:C1/start')

    const moved = await relocateNotebook('C1', 'start', 'guides/start')

    expect(moved).toBe(false)
    expect(fake.callsTo('NotebooksService.Move')).toHaveLength(0)
    expect(ui.toasts.some((t) => t.level === 'error' && t.text === 'Save or discard the changes of this notebook first.')).toBe(true)
    vi.restoreAllMocks()
  })

  it('Given Go refuses the move When it is asked Then the reason is shown and the tab is left alone', async () => {
    fake.answer('NotebooksService.Move', () => Promise.reject(new Error('guides/start already exists')))
    app.tabs = [tab('notebook:C1/start')]

    const moved = await relocateNotebook('C1', 'start', 'guides/start')

    expect(moved).toBe(false)
    expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('already exists'))).toBe(true)
    expect(app.tabs.map((t) => t.node)).toEqual(['notebook:C1/start'])
  })
})

describe('moveNotebookInto', () => {
  it('Given a folder When a notebook is dropped into it Then it is moved to folder/name', async () => {
    fake.answer('NotebooksService.Move', () => undefined)

    await moveNotebookInto('C1', 'start', 'guides')

    expect(fake.callsTo('NotebooksService.Move')).toEqual([['C1', 'start', 'guides/start']])
  })

  it('Given the folder it is already in When it is dropped there Then nothing happens', async () => {
    await moveNotebookInto('C1', 'guides/start', 'guides')

    expect(fake.callsTo('NotebooksService.Move')).toHaveLength(0)
  })

  it('Given the top of the collection When a notebook from a folder is dropped there Then it loses its folder', async () => {
    fake.answer('NotebooksService.Move', () => undefined)

    await moveNotebookInto('C1', 'guides/start', '')

    expect(fake.callsTo('NotebooksService.Move')).toEqual([['C1', 'guides/start', 'start']])
  })
})

describe('renameNotebook', () => {
  const ask = (name = 'start') => {
    renameNotebook('C1', name)
    if (ui.dialog?.kind !== 'prompt') throw new Error('no prompt')
    return ui.dialog
  }

  it('Given a new name When the prompt is answered Then the notebook is moved to it', async () => {
    fake.answer('NotebooksService.Move', () => undefined)

    await ask().done('  begin  ', '', '')

    expect(fake.callsTo('NotebooksService.Move')).toEqual([['C1', 'start', 'begin']])
  })

  it('Given the same name When the prompt is answered Then nothing is asked of Go', async () => {
    await ask().done('start', '', '')

    expect(fake.callsTo('NotebooksService.Move')).toHaveLength(0)
  })

  it('Given a name with characters a notebook cannot have When the prompt is answered Then it is refused with the rule and Go is not asked', async () => {
    await expect(ask().done('bad:name', '', '')).rejects.toThrow('A notebook is named with letters, digits')

    expect(fake.callsTo('NotebooksService.Move')).toHaveLength(0)
  })

  it('Given Go refuses the move When the prompt is answered Then the prompt comes back with a reason', async () => {
    fake.answer('NotebooksService.Move', () => Promise.reject(new Error('begin already exists')))

    await expect(ask().done('begin', '', '')).rejects.toThrow('The notebook was not moved.')
  })
})

describe('duplicateNotebook', () => {
  it('Given a notebook When it is copied Then the copy opens in a tab', async () => {
    fake.answer('NotebooksService.Duplicate', () => 'start copy')

    await duplicateNotebook('C1', 'start')

    expect(app.tabs.map((t) => t.node)).toContain('notebook:C1/start copy')
  })

  it('Given Go cannot copy When it is asked Then an error toast says why and no tab opens', async () => {
    fake.answer('NotebooksService.Duplicate', () => Promise.reject(new Error('the disk is full')))

    await duplicateNotebook('C1', 'start')

    expect(ui.toasts.some((t) => t.level === 'error' && t.text === 'the disk is full')).toBe(true)
    expect(app.tabs).toHaveLength(0)
  })
})

describe('deleteNotebook', () => {
  it('Given Delete When it is asked Then it asks first, saying it goes to the Trash, and deletes only after the answer', async () => {
    fake.answer('NotebooksService.Delete', () => undefined)

    deleteNotebook('C1', 'start')

    expect(ui.dialog?.kind).toBe('confirm')
    if (ui.dialog?.kind !== 'confirm') return
    expect(ui.dialog.text).toBe('start goes to the Trash, from where it can be put back.')
    expect(ui.dialog.action).toBe('Move to Trash')
    expect(fake.callsTo('NotebooksService.Delete')).toHaveLength(0)
    await ui.dialog.done()
    expect(fake.callsTo('NotebooksService.Delete')).toEqual([['C1', 'start']])
    expect(ui.toasts.find((t) => t.text === 'Moved start to the Trash.')?.action?.label).toBe('Open Trash')
  })

  it('Given unsaved changes When Delete is asked Then the question says they are lost', () => {
    vi.spyOn(app, 'isDirty').mockReturnValue(true)

    deleteNotebook('C1', 'start')

    if (ui.dialog?.kind === 'confirm') expect(ui.dialog.text).toContain('Its unsaved changes are lost.')
    vi.restoreAllMocks()
  })

  it('Given the open notebook When it is deleted Then its tab closes', async () => {
    fake.answer('NotebooksService.Delete', () => undefined)
    app.tabs = [tab('notebook:C1/start')]
    deleteNotebook('C1', 'start')

    if (ui.dialog?.kind === 'confirm') await ui.dialog.done()

    expect(app.tabs).toHaveLength(0)
  })

  it('Given Go cannot delete When the question is confirmed Then the failure comes back to the dialog', async () => {
    fake.answer('NotebooksService.Delete', () => Promise.reject(new Error('the trash is not writable')))
    deleteNotebook('C1', 'start')

    await expect(ui.dialog?.kind === 'confirm' ? ui.dialog.done() : Promise.resolve()).rejects.toThrow('the trash is not writable')
  })
})
