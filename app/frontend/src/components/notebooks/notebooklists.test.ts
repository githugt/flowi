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
import CollectionNotebooks from './CollectionNotebooks.svelte'
import NewNotebookDialog from './NewNotebookDialog.svelte'

const targets = [
  { kind: 'request', path: 'auth/login', label: 'Login', method: 'POST', node: '', gives: [], description: '' },
  { kind: 'request', path: 'auth/verify', label: 'Verify', method: 'POST', node: '', gives: [], description: '' },
  { kind: 'flow', path: 'checkout', label: 'Checkout', method: '', node: '', gives: [], description: '' },
]
const styles = [
  { style: 'howto', label: 'How do I call this?', hint: 'One request.', steps: 'one' },
  { style: 'steps', label: 'Steps I pick', hint: 'A block for each.', steps: 'many' },
  { style: 'blank', label: 'Blank page', hint: 'A title.', steps: 'none' },
]
const view = (list = [{ name: 'sign-in', blocks: 2, problems: 0 }, { name: 'refund', blocks: 3, problems: 1 }]): NotebooksView => ({ scopes: [{ scope: 'C1', label: 'Demo shop', notebooks: list, targets }], styles })

beforeEach(() => {
  fake.reset()
  notebooks.stop()
  ui.newNotebook = null
  app.tabs = []
  fake.answer('NotebooksService.State', () => view())
})
afterEach(cleanup)

describe('the Notebooks section of the sidebar', () => {
  it('lists the notebooks with their blocks and flags one whose blocks cannot run', async () => {
    render(NotebooksList)

    await waitFor(() => expect(screen.getByText('sign-in')).toBeTruthy())
    expect(screen.getByLabelText('1 blocks cannot run')).toBeTruthy()
  })

  it('opens a notebook as a tab named for it', async () => {
    render(NotebooksList)
    await waitFor(() => expect(screen.getByText('sign-in')).toBeTruthy())

    await fireEvent.click(screen.getByText('sign-in'))

    expect(app.active).toBe(notebookNode('C1', 'sign-in'))
    expect(app.tabs.find((t) => t.node === notebookNode('C1', 'sign-in'))?.label).toBe('sign-in')
  })

  it('narrows by name when searched, and follows a change Go announces', async () => {
    const { rerender } = render(NotebooksList, { query: 'ref' })
    await waitFor(() => expect(screen.getByText('refund')).toBeTruthy())
    expect(screen.queryByText('sign-in')).toBeNull()

    await rerender({ query: '' })
    fake.emit('notebooks', view([{ name: 'new-one', blocks: 1, problems: 0 }]))

    await waitFor(() => expect(screen.getByText('new-one')).toBeTruthy())
    expect(screen.queryByText('sign-in')).toBeNull()
  })

  it('reads the list again when a collection is added to the workspace', async () => {
    // Before: opening the example mounted a collection that has a notebook, and the section stayed at 0.
    fake.answer('NotebooksService.State', () => view([]))
    render(NotebooksList)
    await waitFor(() => expect(fake.callsTo('NotebooksService.State')).toHaveLength(1))

    fake.answer('NotebooksService.State', () => view([{ name: 'first-login', blocks: 2, problems: 0 }]))
    app.tree = { roots: [] } as never

    await waitFor(() => expect(screen.getByText('first-login')).toBeTruthy())
  })

  it('draws the collection and the folders as the Flows section does, and a fold hides what is in it', async () => {
    // Before: the notebooks were one flat list, with the collection named above only when there was more than one.
    fake.answer('NotebooksService.State', () => view([{ name: 'sign-in', blocks: 2, problems: 0 }, { name: 'guides/start/first', blocks: 1, problems: 0 }]))
    render(NotebooksList)

    await waitFor(() => expect(screen.getByText('first')).toBeTruthy())
    expect(screen.getByRole('treeitem', { name: /Demo shop/ }).getAttribute('aria-level')).toBe('1')
    expect(screen.getByRole('treeitem', { name: /guides/ }).getAttribute('aria-level')).toBe('2')
    expect(screen.getByRole('treeitem', { name: /first/ }).getAttribute('aria-level')).toBe('4')

    await fireEvent.click(screen.getByRole('treeitem', { name: /guides/ }))

    expect(screen.queryByText('first')).toBeNull()
    expect(screen.getByText('sign-in')).toBeTruthy()
    await fireEvent.click(screen.getByRole('treeitem', { name: /guides/ }))
    expect(screen.getByText('first')).toBeTruthy()
  })

  it('opens a notebook of a folder by its whole name', async () => {
    fake.answer('NotebooksService.State', () => view([{ name: 'guides/start', blocks: 1, problems: 0 }]))
    render(NotebooksList)

    await fireEvent.click(await screen.findByRole('treeitem', { name: /start/ }))

    expect(app.active).toBe(notebookNode('C1', 'guides/start'))
    expect(app.tabs.find((t) => t.node === app.active)?.label).toBe('guides/start')
  })

  it('offers the first notebook when there are none', async () => {
    fake.answer('NotebooksService.State', () => view([]))
    render(NotebooksList)

    await fireEvent.click(await screen.findByRole('button', { name: 'New notebook' }))

    expect(ui.newNotebook).not.toBeNull()
  })
})

describe('the Notebooks tab of a collection', () => {
  it('lists this collection\'s notebooks and opens one', async () => {
    render(CollectionNotebooks, { collection: 'C1' })

    await waitFor(() => expect(screen.getByRole('button', { name: 'refund' })).toBeTruthy())
    expect(screen.getByText('1 cannot run')).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'refund' }))
    expect(app.active).toBe(notebookNode('C1', 'refund'))
  })

  it('says there are none and offers a new one for the collection', async () => {
    fake.answer('NotebooksService.State', () => view([]))
    render(CollectionNotebooks, { collection: 'C1' })

    await fireEvent.click(await screen.findByRole('button', { name: 'New notebook…' }))

    expect(ui.newNotebook).toEqual({ scope: 'C1' })
  })
})

describe('the New notebook dialog', () => {
  async function open() {
    ui.newNotebook = { scope: 'C1' }
    render(NewNotebookDialog)
    await waitFor(() => expect(screen.getByLabelText('Title')).toBeTruthy())
  }

  it('suggests a file name from the title until the person types one', async () => {
    await open()

    await fireEvent.input(screen.getByLabelText('Title'), { target: { value: 'Place your first order' } })
    expect((screen.getByLabelText('File name') as HTMLInputElement).value).toBe('place-your-first-order')
    await fireEvent.input(screen.getByLabelText('File name'), { target: { value: 'orders' } })
    await fireEvent.input(screen.getByLabelText('Title'), { target: { value: 'Another title' } })

    expect((screen.getByLabelText('File name') as HTMLInputElement).value).toBe('orders')
  })

  it('creates a notebook from the requests picked, in the order picked, and opens it', async () => {
    fake.answer('NotebooksService.New', (_s: string, name: string) => name)
    await open()
    await fireEvent.input(screen.getByLabelText('Title'), { target: { value: 'Check my sign in' } })

    await fireEvent.click(screen.getByText('Verify'))
    await fireEvent.click(screen.getByText('Login'))
    await fireEvent.click(screen.getByRole('button', { name: 'Create' }))

    await waitFor(() => expect(fake.callsTo('NotebooksService.New')).toHaveLength(1))
    expect(fake.callsTo('NotebooksService.New')[0]).toEqual(['C1', 'check-my-sign-in', 'Check my sign in', 'steps', [{ kind: 'request', target: 'auth/verify' }, { kind: 'request', target: 'auth/login' }]])
    await waitFor(() => expect(app.active).toBe(notebookNode('C1', 'check-my-sign-in')))
    expect(ui.newNotebook).toBeNull()
  })

  it('does not create until something is picked, except for a blank page', async () => {
    await open()
    await fireEvent.input(screen.getByLabelText('Title'), { target: { value: 'Notes' } })
    const create = screen.getByRole('button', { name: 'Create' }) as HTMLButtonElement
    expect(create.disabled).toBe(true)

    await fireEvent.click(screen.getByRole('radio', { name: /Blank page/ }))

    expect(create.disabled).toBe(false)
  })

  it('refuses a name this collection already has, and one the library would not take', async () => {
    await open()
    await fireEvent.click(screen.getByRole('radio', { name: /Blank page/ }))

    await fireEvent.input(screen.getByLabelText('File name'), { target: { value: 'sign-in' } })
    expect(screen.getByText(/already has a notebook called sign-in/)).toBeTruthy()
    expect((screen.getByRole('button', { name: 'Create' }) as HTMLButtonElement).disabled).toBe(true)

    await fireEvent.input(screen.getByLabelText('File name'), { target: { value: 'a//b' } })
    expect(screen.getByText(/Use letters, digits/)).toBeTruthy()
  })

  it('keeps only the first pick when the style is one request', async () => {
    await open()
    await fireEvent.click(screen.getByText('Login'))
    await fireEvent.click(screen.getByText('Verify'))

    await fireEvent.click(screen.getByRole('radio', { name: /How do I call this/ }))

    expect(screen.getAllByLabelText(/^Step \d/)).toHaveLength(1)
  })
})
