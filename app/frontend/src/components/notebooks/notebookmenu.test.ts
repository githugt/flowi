// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import type { NotebooksView } from '$lib/app/types'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { notebooks } from '$lib/notebooks/notebooks.svelte'
import { notebookNode } from '$lib/notebooks/notebooks'
import NotebooksList from './NotebooksList.svelte'

const view = (list: { name: string; blocks: number; problems: number }[]): NotebooksView => ({ scopes: [{ scope: 'C1', label: 'Demo shop', notebooks: list, targets: [] }], styles: [] })
const items = () => ui.menu?.items.map((i) => i.label).filter(Boolean) ?? []
const run = (label: string) => ui.menu?.items.find((i) => i.label === label)?.run()

beforeEach(() => {
  fake.reset()
  notebooks.stop()
  ui.menu = null
  ui.dialog = null
  app.tabs = []
  fake.answer('NotebooksService.State', () => view([{ name: 'sign-in', blocks: 2, problems: 0 }, { name: 'guides/start', blocks: 1, problems: 0 }]))
})
afterEach(cleanup)

describe('the menu of a notebook in the sidebar', () => {
  it('opens on a right-click with what can be done to the notebook', async () => {
    // Before: a right-click on a notebook did nothing, so it could not be renamed, moved, copied or deleted.
    render(NotebooksList)

    await fireEvent.contextMenu(await screen.findByText('sign-in'), { clientX: 40, clientY: 60 })

    expect(items()).toEqual(['Open', 'Rename or move…', 'Duplicate', 'Delete…'])
  })

  it('asks before it deletes, then closes the tab and moves the notebook to the Trash', async () => {
    render(NotebooksList)
    await fireEvent.click(await screen.findByText('sign-in'))
    await fireEvent.contextMenu(screen.getByText('sign-in'), { clientX: 40, clientY: 60 })

    run('Delete…')

    expect(ui.dialog?.kind).toBe('confirm')
    expect(fake.called('NotebooksService.Delete')).toBe(false)
    await (ui.dialog as { done: () => Promise<unknown> }).done()
    expect(fake.called('NotebooksService.Delete', 'C1', 'sign-in')).toBe(true)
    expect(app.tabs.some((t) => t.node === notebookNode('C1', 'sign-in'))).toBe(false)
  })

  it('renames or moves with the name typed, a folder in front moving it there', async () => {
    render(NotebooksList)
    await fireEvent.contextMenu(await screen.findByText('sign-in'), { clientX: 40, clientY: 60 })

    run('Rename or move…')
    expect(ui.dialog?.kind).toBe('prompt')
    await (ui.dialog as { done: (t: string) => Promise<unknown> }).done('guides/log-in')

    expect(fake.called('NotebooksService.Move', 'C1', 'sign-in', 'guides/log-in')).toBe(true)
  })

  it('refuses a name a notebook cannot have without asking Go', async () => {
    render(NotebooksList)
    await fireEvent.contextMenu(await screen.findByText('sign-in'), { clientX: 40, clientY: 60 })
    run('Rename or move…')

    await expect((ui.dialog as { done: (t: string) => Promise<unknown> }).done('../up')).rejects.toThrow(/named with letters/)

    expect(fake.called('NotebooksService.Move')).toBe(false)
  })

  it('copies a notebook and opens the copy', async () => {
    fake.answer('NotebooksService.Duplicate', () => 'sign-in-copy')
    render(NotebooksList)
    await fireEvent.contextMenu(await screen.findByText('sign-in'), { clientX: 40, clientY: 60 })

    run('Duplicate')

    await waitFor(() => expect(app.active).toBe(notebookNode('C1', 'sign-in-copy')))
  })

  it('moves a notebook to the folder it is dragged onto, and not to the one it is already in', async () => {
    // Before: a notebook stayed in the folder it was made in.
    render(NotebooksList)
    const row = (await screen.findByText('sign-in')).closest('button')!
    const folder = screen.getByRole('treeitem', { name: /guides/ })
    row.setPointerCapture = () => {}
    document.elementFromPoint = () => folder

    await fireEvent.pointerDown(row, { button: 0, clientY: 10 })
    await fireEvent.pointerMove(row, { clientY: 40 })
    await fireEvent.pointerUp(row, { clientY: 40 })

    await waitFor(() => expect(fake.called('NotebooksService.Move', 'C1', 'sign-in', 'guides/sign-in')).toBe(true))
  })

  it('opens a menu on the collection to start a notebook in it', async () => {
    render(NotebooksList)

    await fireEvent.contextMenu(await screen.findByRole('treeitem', { name: /Demo shop/ }), { clientX: 10, clientY: 10 })
    run('New notebook…')

    expect(ui.newNotebook).toEqual({ scope: 'C1' })
  })
})
