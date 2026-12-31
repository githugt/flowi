// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import { CollectionPage, PageEndpoint } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import CollectionScreen from './CollectionScreen.svelte'
import EnvManageScreen from './EnvManageScreen.svelte'
import TrashSettings from './TrashSettings.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts = []
  app.tree = null
  app.settings = null
})
afterEach(cleanup)

const endpoint = (path: string, over: object = {}) => new PageEndpoint({ node: `r:${path}`, path, name: path, summary: '', verb: 'GET', where: `/${path}`, folder: '', tags: [], operation: '', versions: ['1'], used: ['smoke'], statuses: [{ status: 200, seen: true }], unread: 0, writes: '', checkable: true, ...over })

function page() {
  const p = new CollectionPage({ id: 'c1' })
  Object.assign(p.about, { name: 'Shop', description: 'Orders and payments', documents: [], counts: [], notIncluded: [] })
  p.endpoints = [endpoint('orders/list'), endpoint('orders/pay', { verb: 'POST', used: [] })] as never
  p.state.problems = [{ kind: 'flow', subject: 'smoke', node: 'f:smoke', why: 'its last run failed', notes: ['step pay was 500'] }] as never
  p.state.flows = [{ name: 'smoke', node: 'f:smoke', status: 'failed', env: 'dev', ran: '' }] as never
  p.state.requestsTotal = 2
  return p
}

describe('the collection page', () => {
  async function shown(value = page()) {
    fake.answer('CollectionService.Page', () => value)
    fake.answer('CollectionService.SpecRules', () => ({ rules: [], problem: '' }))
    fake.answer('CollectionService.IgnoredProblems', () => [])
    fake.answer('CollectionService.VariableTable', () => ({ names: [], envs: [], selected: '' }))
    fake.answer('ManagerService.Variables', () => [])
    fake.answer('ManagerService.KeptSpecs', () => [])
    render(CollectionScreen, { node: 'screen:collection:c1' })
    await screen.findByRole('heading', { name: 'Shop' })
  }

  it('shows what the collection is and lists its endpoints with the flows that call them', async () => {
    await shown()

    expect(screen.getByText('Orders and payments')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'orders/list' })).toBeTruthy()
    expect(screen.getByText('no flow calls it')).toBeTruthy()
    await fireEvent.input(screen.getByRole('searchbox', { name: 'Filter endpoints' }), { target: { value: 'pay' } })
    expect(screen.queryByRole('button', { name: 'orders/list' })).toBeNull()
  })

  it('counts what needs attention on the Health tab and says why', async () => {
    await shown()

    await fireEvent.click(screen.getByRole('tab', { name: /Health/ }))

    expect(screen.getByText('its last run failed')).toBeTruthy()
    expect(screen.getByText('step pay was 500')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Check drift on every flow' })).toBeTruthy()
  })

  it('saves the name and description edited in its dialog', async () => {
    fake.answer('ManagerService.SetDetails', () => false)
    await shown()

    await fireEvent.click(screen.getByRole('button', { name: 'Edit details…' }))
    const dialog = screen.getByRole('dialog', { name: 'Name and description' })
    await fireEvent.input(within(dialog).getByRole('textbox', { name: 'Collection name' }), { target: { value: 'Shop 2' } })
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Save' }))

    await waitFor(() => expect(fake.callsTo('ManagerService.SetDetails')).toEqual([['c1', 'Shop 2', 'Orders and payments', false]]))
  })

  it('says why the page could not be read', async () => {
    fake.answer('CollectionService.Page', () => Promise.reject(new Error('collection "c1" is not in the workspace')))
    render(CollectionScreen, { node: 'screen:collection:c1' })

    expect(await screen.findByText(/is not in the workspace/)).toBeTruthy()
  })
})

const env = (name: string, over: object = {}) => ({ file: `${name}.env.yaml`, name, groups: [], base: '', vars: 3, colour: '', protected: false, warning: '', ...over })

describe('managing environments', () => {
  const manage = (envs: object[] = [env('dev'), env('prod', { protected: true, groups: ['eu'] })]) => ({ envs, groups: [{ name: '', label: 'Default', count: 1 }, { name: 'eu', label: 'eu', count: 1 }], colours: ['red'] })

  it('lists each environment with its groups and whether it asks before writes', async () => {
    fake.answer('EnvironmentService.Manage', () => manage())
    render(EnvManageScreen)

    const table = await screen.findByRole('table')
    expect(within(table).getByText('asks before writes')).toBeTruthy()
    expect(within(table).getByRole('button', { name: 'Remove prod from eu' })).toBeTruthy()
    expect((screen.getAllByRole('button', { name: 'Compare' })[0] as HTMLButtonElement).disabled).toBe(true)
  })

  it('takes an environment out of a group, and asks before rewriting a file with comments', async () => {
    let refused = 'prod'
    fake.answer('EnvironmentService.Manage', () => manage())
    fake.answer('EnvironmentService.MoveToGroups', () => ({ refused }))
    render(EnvManageScreen)

    await fireEvent.click(await screen.findByRole('button', { name: 'Remove prod from eu' }))

    await waitFor(() => expect(ui.dialog).toMatchObject({ title: 'Rewrite prod?' }))
    expect(fake.callsTo('EnvironmentService.MoveToGroups')).toEqual([[['prod.env.yaml'], [], false]])
  })

  it('asks before deleting a group, saying no environment is deleted', async () => {
    fake.answer('EnvironmentService.Manage', () => manage())
    render(EnvManageScreen)

    await fireEvent.click(await screen.findByRole('button', { name: 'Delete' }))

    expect(JSON.stringify(ui.dialog)).toContain('No environment is deleted.')
    expect(fake.called('EnvironmentService.DeleteGroup')).toBe(false)
  })

  it('offers to make one when there is none, and tells a failed read', async () => {
    fake.answer('EnvironmentService.Manage', () => manage([]))
    render(EnvManageScreen)
    expect(await screen.findByText('No environment yet')).toBeTruthy()
    cleanup()
    fake.answer('EnvironmentService.Manage', () => Promise.reject(new Error('unreadable')))

    render(EnvManageScreen)

    expect((await screen.findByRole('alert')).textContent).toContain('unreadable')
  })
})

describe('automatic clean-up of Scratch and the Trash', () => {
  const settings = (values: Record<string, string>) => ({ groups: [{ fields: Object.entries(values).map(([name, value]) => ({ name, value, userSet: false })) }] })
  const names = { 'ui.drafts_trash_over_enabled': 'false', 'ui.drafts_trash_over': '20', 'ui.drafts_trash_after': '0s', 'ui.trash_purge_after': '0s' }

  it('turns a count limit on, and refuses a number that is not whole', async () => {
    fake.answer('SettingsService.Set', () => undefined)
    app.settings = settings(names) as never
    render(TrashSettings)
    await fireEvent.change(screen.getByLabelText('Clean up Scratch automatically'), { target: { value: 'count' } })
    await waitFor(() => expect(fake.callsTo('SettingsService.Set')).toEqual([['ui.drafts_trash_after', '0s'], ['ui.drafts_trash_over_enabled', 'true']]))
    cleanup()
    fake.reset()
    app.settings = settings({ ...names, 'ui.drafts_trash_over_enabled': 'true' }) as never
    render(TrashSettings)

    const box = screen.getByRole('textbox', { name: 'Number of requests Scratch keeps' })
    await fireEvent.input(box, { target: { value: '2.5' } })
    await fireEvent.blur(box)

    expect(screen.getByRole('alert').textContent).toContain('Use a whole number from 1 to')
    expect(fake.called('SettingsService.Set')).toBe(false)
  })

  it('turns the rules on and off from the switches of the Trash tab card', async () => {
    // Before: the Trash tab showed the two drop-downs of Settings above what had been deleted.
    fake.answer('SettingsService.Set', () => undefined)
    app.settings = settings(names) as never
    render(TrashSettings, { card: true })

    await fireEvent.click(screen.getByRole('switch', { name: 'Empty the Trash automatically' }))

    await waitFor(() => expect(fake.callsTo('SettingsService.Set')).toEqual([['ui.trash_purge_after', '720h']]))
  })

  it('sets how long the Trash keeps an item', async () => {
    fake.answer('SettingsService.Set', () => undefined)
    app.settings = settings(names) as never
    render(TrashSettings)

    await fireEvent.change(screen.getByLabelText('Empty the Trash automatically'), { target: { value: 'age' } })

    await waitFor(() => expect(fake.callsTo('SettingsService.Set')[0]?.[0]).toBe('ui.trash_purge_after'))
  })
})
