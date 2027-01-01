// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { fake } from '$lib/testing/fakewails'
import { Panels, SettingsView, SidebarView, Tree } from '../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import App from './App.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const node = (id: string, label: string, kind: string, children: object[] = [], over: object = {}) => ({ id, label, kind, method: '', type: '', typeName: '', where: '', name: label, draft: false, scratch: false, tree: true, detail: '', status: '', tags: [], children, ...over })
const tree = () =>
  new Tree({
    name: 'Work', folder: '/work', environments: ['dev'], envColours: {}, selected: 'dev', protected: false,
    roots: [node('c:shop', 'Shop', 'collection', [node('g:shop', 'Requests', 'requests', [node('r:list', 'List orders', 'request', [], { method: 'GET' })])])],
  } as never)

beforeEach(() => {
  fake.reset()
  fake.answer('PanelsService.State', () => new Panels({ log: [], problems: [], history: [], logSeq: 0 }))
  fake.answer('WorkspaceService.Tree', tree)
  fake.answer('WorkspaceService.Sidebar', () => new SidebarView({ favourites: [], recent: [] }))
  fake.answer('SettingsService.State', () => new SettingsView({ groups: [], appearance: { view: 'advanced', theme: 'system' } } as never))
  fake.answer('EnvironmentService.States', () => [])
  fake.answer('SessionService.Restore', () => [])
  fake.answer('SessionService.ShowWelcome', () => false)
  fake.answer('SessionService.RestoreTabGroups', () => [])
  fake.answer('WelcomeService.NeedsYou', () => ({ items: [] }))
  fake.answer('TrashService.Sweep', () => 0)
  fake.answer('WorkspaceService.EnvironmentOffers', () => [])
  fake.answer('WorkspaceService.Location', () => ({ name: '', path: '', branch: '', scratch: false, collection: '' }))
  fake.answer('WorkspaceService.Details', () => null)
})
afterEach(() => {
  cleanup()
  app.tabs = []
  app.tree = null
})

const started = async () => {
  render(App)
  await screen.findByText('Shop')
}

describe('the main window', () => {
  it('starts with the workspace tree and the environment in use', async () => {
    await started()

    expect(screen.getByRole('tree', { name: 'Requests, flows and environments' })).toBeTruthy()
    expect(screen.getAllByText('dev').length).toBeGreaterThan(0)
    expect(app.error).toBeFalsy()
  })

  it('opens the request clicked in the tree as a tab', async () => {
    fake.answer('RequestService.Open', () => undefined)
    await started()

    // Folders start shut: each is opened with the right arrow, as from the keyboard.
    for (const name of [/Shop/]) {
      const row = await screen.findByRole('treeitem', { name })
      if (row.getAttribute('aria-expanded') !== 'true') await fireEvent.keyDown(row, { key: 'ArrowRight' })
    }
    await fireEvent.click(await screen.findByRole('treeitem', { name: /List orders/ }))

    await waitFor(() => expect(fake.callsTo('RequestService.Open')[0]).toEqual(['r:list']))
  })

  it('shows why it could not start', async () => {
    fake.answer('WorkspaceService.Tree', () => Promise.reject(new Error('the workspace file is damaged')))

    render(App)

    expect(await screen.findByText(/Could not start: the workspace file is damaged/)).toBeTruthy()
  })
})
