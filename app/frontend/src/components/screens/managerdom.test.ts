// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import ManagerScreen from './ManagerScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts = []
  ui.newCollection = false
  app.tree = null
  app.tabs = []
  fake.answer('ManagerService.Variables', () => [{ Key: 'region', Value: 'eu' }])
  fake.answer('ManagerService.RepoAdvice', () => ['Add *.examples/ to .gitignore: they can hold what the API returned.'])
  fake.answer('ManagerService.KeptSpecs', () => [{ name: 'shop', spec: 'shop.yaml', overlays: [] }])
  fake.answer('ManagerService.Health', () => ({ requests: 32, flows: 5, runs: 'nnnnnnpf', state: 'changes', text: '3 changes in spec', hint: 'Files that Update from spec would add.' }))
})
afterEach(cleanup)

const collection = (over: object = {}) => ({ id: 'c1', name: 'Shop', path: '/work/shop', missing: false, draft: false, deps: [{ name: 'Common', repo: 'git@host:common', mounted: false }], ...over })

async function shown(collections: object[]) {
  fake.answer('ManagerService.State', () => ({ collections }))
  render(ManagerScreen)
  await waitFor(() => expect(fake.called('ManagerService.State')).toBe(true))
}

describe('the Workspaces screen', () => {
  it('says there is no collection yet and offers to make one', async () => {
    await shown([])

    await fireEvent.click((await screen.findAllByRole('button', { name: 'New collection…' }))[0]!)

    expect(screen.getByText('No collections yet')).toBeTruthy()
    expect(ui.newCollection).toBe(true)
  })

  // Before: a card was a name, a path and the same buttons; how its runs and its spec stood was not on it.
  it('shows on the card what a collection holds, how its runs went and how it stands with its spec', async () => {
    await shown([collection()])

    expect(await screen.findByText('3 changes in spec')).toBeTruthy()
    expect(screen.getByText('32')).toBeTruthy()
    expect(screen.getByRole('img', { name: 'Latest runs, oldest first: passed, failed' })).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Open' }))
    expect(app.tabs.at(-1)?.label).toBe('Shop')
  })

  // The rarer actions are in the card's menu; its details open under it.
  const fromMenu = async (label: string) => {
    await fireEvent.click(await screen.findByRole('button', { name: 'More for Shop' }))
    ui.menu!.items.find((i) => i.label === label)!.run!()
  }

  it('shows in its details the spec, what it depends on and the git advice, and takes the advice', async () => {
    fake.answer('GitService.AddToGitignore', () => 'Added to .gitignore')
    await shown([collection()])

    await fromMenu('Variables and details')

    expect(await screen.findByText('shop.yaml')).toBeTruthy()
    expect(screen.getByText('/work/shop')).toBeTruthy()
    expect(screen.getByText('git@host:common')).toBeTruthy()
    await fireEvent.click(await screen.findByRole('button', { name: 'Add to .gitignore' }))
    await waitFor(() => expect(ui.toasts.at(-1)?.text).toBe('Added to .gitignore'))
    expect(fake.callsTo('GitService.AddToGitignore')).toEqual([['c1']])
  })

  it('asks before unmounting', async () => {
    await shown([collection()])

    await fromMenu('Unmount…')

    expect(fake.called('ManagerService.Unmount')).toBe(false)
    expect(ui.dialog).toMatchObject({ title: 'Unmount Shop?' })
  })

  it('moves a missing one once a new place is given', async () => {
    fake.answer('ManagerService.Relocate', () => undefined)
    await shown([collection({ missing: true })])
    const relocate = (await screen.findByRole('button', { name: 'Relocate' })) as HTMLButtonElement
    expect(relocate.disabled).toBe(true)

    await fireEvent.input(screen.getByRole('textbox', { name: 'New location' }), { target: { value: '/work/shop2' } })
    await fireEvent.click(relocate)

    await waitFor(() => expect(fake.callsTo('ManagerService.Relocate')).toEqual([['c1', '/work/shop2']]))
    expect(screen.queryByRole('button', { name: 'Open' })).toBeNull()
  })

  it('saves a draft into a folder, and asks before deleting it', async () => {
    fake.answer('ManagerService.SaveDraft', () => undefined)
    fake.answer('ManagerService.DiscardQuestion', () => ({ title: 'Delete draft', text: 'Its 2 requests are deleted.', action: 'Delete' }))
    await shown([collection({ draft: true, path: '' })])

    await fireEvent.click(await screen.findByRole('button', { name: 'Save to a folder…' }))
    await fireEvent.input(screen.getByRole('textbox', { name: 'Move it into this empty folder' }), { target: { value: '/work/new' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Save here' }))
    await fromMenu('Delete…')

    await waitFor(() => expect(ui.dialog).toMatchObject({ title: 'Delete draft' }))
    expect(fake.callsTo('ManagerService.SaveDraft')).toEqual([['c1', '/work/new']])
    expect(fake.called('ManagerService.Discard')).toBe(false)
  })

  // Before: Enter in the folder's path did nothing.
  it('saves a draft into the folder typed when Enter is pressed', async () => {
    fake.answer('ManagerService.SaveDraft', () => undefined)
    await shown([collection({ draft: true, path: '' })])

    await fireEvent.click(await screen.findByRole('button', { name: 'Save to a folder…' }))
    const box = screen.getByRole('textbox', { name: 'Move it into this empty folder' })
    await fireEvent.input(box, { target: { value: '/work/new' } })
    await fireEvent.keyDown(box, { key: 'Enter' })

    await waitFor(() => expect(fake.callsTo('ManagerService.SaveDraft')).toEqual([['c1', '/work/new']]))
  })

  it('mounts a folder, opens an Arazzo document and a run bundle', async () => {
    for (const m of ['Mount', 'OpenArazzo', 'OpenBundle']) fake.answer(`ManagerService.${m}`, () => undefined)
    await shown([])
    const press = async (label: RegExp, value: string, button: string) => {
      const box = screen.getByRole('textbox', { name: label })
      await fireEvent.input(box, { target: { value } })
      await fireEvent.click(within(box.closest<HTMLElement>('.ask')!).getByRole('button', { name: button }))
    }
    const choose = (name: RegExp) => fireEvent.click(screen.getByRole('button', { name }))

    await choose(/^Open a folder/)
    await press(/Folder with a flowi\.yaml/, '/work/a', 'Mount')
    await choose(/^Open an Arazzo file/)
    await press(/arazzo/i, '/work/b.arazzo.yaml', 'Open')
    await choose(/run bundle/)
    await press(/flowi-run/, '/work/c.flowi-run', 'Open')

    expect(['Mount', 'OpenArazzo', 'OpenBundle'].map((m) => fake.callsTo(`ManagerService.${m}`)[0]?.[0])).toEqual(['/work/a', '/work/b.arazzo.yaml', '/work/c.flowi-run'])
  })

  it('tells why the workspace could not be read', async () => {
    fake.answer('ManagerService.State', () => ({ collections: [], error: 'the workspace file is damaged' }))
    render(ManagerScreen)

    expect(await screen.findByText('the workspace file is damaged')).toBeTruthy()
  })
})
