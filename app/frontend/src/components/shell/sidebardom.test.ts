// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import Sidebar from './Sidebar.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The sidebar tree over a fake Go: the part of the window a keyboard or a screen reader reaches first. One row is the
// tab stop and the arrows walk the rest; rows say their level and whether they are open; the search narrows the rows.

const req = (id: string, label: string, method = 'GET') => ({ id, kind: 'request', label, method })
const tree = () => ({
  name: 'Demo',
  folder: '',
  roots: [
    {
      id: 'c:C1',
      kind: 'collection',
      label: 'Shop',
      // Go groups a collection's children: the requests are under a "requests" group.
      children: [
        {
          id: 'g:C1:requests',
          kind: 'requests',
          label: 'Requests',
          children: [{ id: 'd:C1:orders', kind: 'folder', label: 'orders', tree: 'requests', children: [req('r:C1:R1', 'List orders'), req('r:C1:R2', 'Get order')] }, req('r:C1:R3', 'Health check')],
        },
      ],
    },
  ],
  environments: [],
  envColours: {},
  protected: [],
  selected: '',
})

beforeEach(() => {
  fake.reset()
  localStorage.clear()
  ui.dialog = null
  app.tabs = []
  app.active = ''
  app.marked = []
  app.tree = tree() as never
  fake.answer('FlowService.Open', () => ({}))
  fake.answer('RequestService.Open', () => ({}))
})
afterEach(cleanup)

const rows = () => screen.queryAllByRole('treeitem')
const row = (name: string | RegExp) => screen.getByRole('treeitem', { name })
// Every stop of the arrow keys: the section headings and the rows, top to bottom.
const stops = () => [...screen.getByRole('tree', { name: 'Requests, flows and environments' }).querySelectorAll<HTMLElement>('[data-tree-stop]')]
const folder = () => rows().find((r) => r.textContent?.trim().startsWith('orders') && r.getAttribute('aria-level') === '2')!

describe('the sidebar tree', () => {
  it('Given a workspace When the sidebar shows Then the tree is a named multi-select tree whose rows state their level', async () => {
    render(Sidebar, { width: 300 })

    const tree = await screen.findByRole('tree', { name: 'Requests, flows and environments' })
    expect(tree.getAttribute('aria-multiselectable')).toBe('true')
    await waitFor(() => expect(rows().length).toBeGreaterThan(2))
    const shop = row(/Shop/)
    expect(shop.getAttribute('aria-level')).toBe('1')
    expect(shop.getAttribute('aria-expanded')).not.toBeNull()
  })

  it('Given the tree When it shows Then exactly one row is a tab stop', async () => {
    render(Sidebar, { width: 300 })
    await waitFor(() => expect(rows().length).toBeGreaterThan(2))

    await waitFor(() => expect(stops().filter((r) => r.tabIndex === 0)).toHaveLength(1))
  })

  it('Given a row has the focus When ArrowDown and ArrowUp are pressed Then the focus walks the stops in order and stops at the ends', async () => {
    render(Sidebar, { width: 300 })
    await waitFor(() => expect(rows().length).toBeGreaterThan(2))
    const all = stops()
    all[1].focus()

    await fireEvent.keyDown(all[1], { key: 'ArrowDown' })
    expect(document.activeElement).toBe(all[2])
    await fireEvent.keyDown(all[2], { key: 'ArrowUp' })
    expect(document.activeElement).toBe(all[1])
    all[0].focus()
    await fireEvent.keyDown(all[0], { key: 'ArrowUp' })
    expect(document.activeElement).toBe(all[0])
  })

  it('Given a row has the focus When End and Home are pressed Then the focus goes to the last and the first stop', async () => {
    render(Sidebar, { width: 300 })
    await waitFor(() => expect(rows().length).toBeGreaterThan(2))
    const all = stops()
    all[1].focus()

    await fireEvent.keyDown(all[1], { key: 'End' })
    expect(document.activeElement).toBe(all[all.length - 1])
    await fireEvent.keyDown(all[all.length - 1], { key: 'Home' })

    expect(document.activeElement).toBe(all[0])
  })

  it('Given an open group When ArrowLeft is pressed Then it folds, and ArrowRight opens it again', async () => {
    render(Sidebar, { width: 300 })
    await waitFor(() => expect(rows().length).toBeGreaterThan(2))
    const orders = folder()
    orders.focus()
    expect(orders.getAttribute('aria-expanded')).toBe('true')

    await fireEvent.keyDown(orders, { key: 'ArrowLeft' })

    await waitFor(() => expect(folder().getAttribute('aria-expanded')).toBe('false'))
    expect(screen.queryByRole('treeitem', { name: /List orders/ })).toBeNull()
    await fireEvent.keyDown(folder(), { key: 'ArrowRight' })
    await waitFor(() => expect(folder().getAttribute('aria-expanded')).toBe('true'))
    expect(screen.getByRole('treeitem', { name: /List orders/ })).toBeTruthy()
  })

  it('Given letters typed on a row When they spell a name Then the focus jumps to that row', async () => {
    render(Sidebar, { width: 300 })
    await waitFor(() => expect(rows().length).toBeGreaterThan(2))
    const first = rows()[0]
    first.focus()

    await fireEvent.keyDown(first, { key: 'h' })

    await waitFor(() => expect(document.activeElement).toBe(row(/Health check/)))
  })

  it('Given a request row When it is pressed Then that request opens and is the current item', async () => {
    render(Sidebar, { width: 300 })
    await waitFor(() => expect(rows().length).toBeGreaterThan(2))

    await fireEvent.click(row(/Health check/))

    await waitFor(() => expect(app.active).toBe('r:C1:R3'))
    await waitFor(() => expect(row(/Health check/).getAttribute('aria-current')).toBe('true'))
  })
})

describe('the sidebar search', () => {
  it('Given the search button When it is pressed Then the field opens with a name, and Escape empties it', async () => {
    render(Sidebar, { width: 300 })
    await fireEvent.click(await screen.findByRole('button', { name: 'Search the list' }))

    const field = (await screen.findByLabelText(/^Jump to a request, flow or environment/)) as HTMLInputElement
    await fireEvent.input(field, { target: { value: 'health' } })
    expect(field.value).toBe('health')
    await fireEvent.keyDown(field, { key: 'Escape' })

    expect(field.value).toBe('')
  })

  it('Given a query When it matches Then only the matching rows stay, and Enter opens the first hit', async () => {
    render(Sidebar, { width: 300 })
    await fireEvent.click(await screen.findByRole('button', { name: 'Search the list' }))
    const field = (await screen.findByLabelText(/^Jump to a request, flow or environment/)) as HTMLInputElement

    await fireEvent.input(field, { target: { value: 'health' } })

    await waitFor(() => expect(screen.queryByRole('treeitem', { name: /List orders/ })).toBeNull())
    expect(row(/Health check/)).toBeTruthy()
    await fireEvent.keyDown(field, { key: 'Enter' })
    await waitFor(() => expect(app.active).toBe('r:C1:R3'))
  })

  it('Given a query that matches nothing When it is typed Then no row is left', async () => {
    render(Sidebar, { width: 300 })
    await fireEvent.click(await screen.findByRole('button', { name: 'Search the list' }))
    const field = (await screen.findByLabelText(/^Jump to a request, flow or environment/)) as HTMLInputElement

    await fireEvent.input(field, { target: { value: 'zzz-no-such-request' } })

    await waitFor(() => expect(rows().filter((r) => /List orders|Health check|Get order/.test(r.textContent ?? ''))).toHaveLength(0))
  })

  it('Given a field with a query When ArrowDown is pressed Then the focus moves into the list', async () => {
    render(Sidebar, { width: 300 })
    await fireEvent.click(await screen.findByRole('button', { name: 'Search the list' }))
    const field = (await screen.findByLabelText(/^Jump to a request, flow or environment/)) as HTMLInputElement
    await fireEvent.input(field, { target: { value: 'order' } })
    await waitFor(() => expect(rows().length).toBeGreaterThan(0))

    await fireEvent.keyDown(field, { key: 'ArrowDown' })

    expect(document.activeElement?.getAttribute('role')).toBe('treeitem')
  })
})

describe('the sidebar head', () => {
  it('Given the view button When it is pressed Then the list is shown as a list and the choice is remembered', async () => {
    render(Sidebar, { width: 300 })

    await fireEvent.click(await screen.findByRole('button', { name: 'Show as a list' }))

    await screen.findByRole('button', { name: 'Show as a tree' })
    expect(Object.values(localStorage).length).toBeGreaterThan(0)
  })

  it('Given the workspace name When it is pressed Then a menu of workspace actions opens', async () => {
    fake.answer('WorkspaceListService.List', () => [])
    render(Sidebar, { width: 300 })

    await fireEvent.click(await screen.findByRole('button', { name: /Demo/ }))

    const items = await screen.findAllByRole('menuitem', { hidden: true })
    const names = items.map((i) => i.textContent?.trim())
    expect(names).toContain('New workspace…')
    expect(names).toContain('Rename workspace…')
    expect(names).toContain('Settings')
  })
})
