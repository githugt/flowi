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

  it('shows a collection with its spec, what it depends on and the git advice, and takes the advice', async () => {
    fake.answer('GitService.AddToGitignore', () => 'Added to .gitignore')
    await shown([collection()])

    expect(await screen.findByText('shop.yaml')).toBeTruthy()
    expect(screen.getByText('/work/shop')).toBeTruthy()
    expect(screen.getByText('git@host:common')).toBeTruthy()
    await fireEvent.click(await screen.findByRole('button', { name: 'Add to .gitignore' }))

    await waitFor(() => expect(ui.toasts.at(-1)?.text).toBe('Added to .gitignore'))
    expect(fake.callsTo('GitService.AddToGitignore')).toEqual([['c1']])
  })

  it('asks before unmounting', async () => {
    await shown([collection()])

    await fireEvent.click(await screen.findByRole('button', { name: 'Unmount…' }))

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
    expect(screen.queryByText('Variables')).toBeNull()
  })

  it('saves a draft into a folder, and asks before deleting it', async () => {
    fake.answer('ManagerService.SaveDraft', () => undefined)
    fake.answer('ManagerService.DiscardQuestion', () => ({ title: 'Delete draft', text: 'Its 2 requests are deleted.', action: 'Delete' }))
    await shown([collection({ draft: true, path: '' })])

    await fireEvent.input(await screen.findByRole('textbox', { name: 'Move it into this empty folder' }), { target: { value: '/work/new' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Save here' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Delete…' }))

    await waitFor(() => expect(ui.dialog).toMatchObject({ title: 'Delete draft' }))
    expect(fake.callsTo('ManagerService.SaveDraft')).toEqual([['c1', '/work/new']])
    expect(fake.called('ManagerService.Discard')).toBe(false)
  })

  it('mounts a folder, opens an Arazzo document and a run bundle', async () => {
    for (const m of ['Mount', 'OpenArazzo', 'OpenBundle']) fake.answer(`ManagerService.${m}`, () => undefined)
    await shown([])
    const press = async (label: RegExp, value: string, button: string) => {
      const box = screen.getByRole('textbox', { name: label })
      await fireEvent.input(box, { target: { value } })
      await fireEvent.click(within(box.parentElement!.parentElement!.parentElement!).getByRole('button', { name: button }))
    }

    await press(/Folder with a flowi\.yaml/, '/work/a', 'Mount')
    await press(/arazzo/i, '/work/b.arazzo.yaml', 'Open')
    await press(/flowi-run/, '/work/c.flowi-run', 'Open')

    expect(['Mount', 'OpenArazzo', 'OpenBundle'].map((m) => fake.callsTo(`ManagerService.${m}`)[0]?.[0])).toEqual(['/work/a', '/work/b.arazzo.yaml', '/work/c.flowi-run'])
  })

  it('tells why the workspace could not be read', async () => {
    fake.answer('ManagerService.State', () => ({ collections: [], error: 'the workspace file is damaged' }))
    render(ManagerScreen)

    expect(await screen.findByText('the workspace file is damaged')).toBeTruthy()
  })
})
