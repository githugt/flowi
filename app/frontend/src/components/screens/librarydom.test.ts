// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import AuthsScreen from './AuthsScreen.svelte'
import BlueprintsScreen from './BlueprintsScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts = []
  app.tree = null
})
afterEach(cleanup)

const field = (name: string, value = '') => ({ name, label: name, value, secret: false, multiline: false, options: [], hint: '', placeholder: '', required: false })
const auth = (over: object = {}) => ({ key: 'c1/partner', collection: 'c1', collectionName: 'Shop', name: 'partner', description: 'The partner key', scheme: 'scheme:apikey', schemeLabel: 'API key', fields: [field('name', 'X-Key'), field('value', '{{secret.key}}')], uses: ['orders/list'], ...over })
const auths = (list = [auth()]) => ({ auths: list, collections: [{ id: 'c1', label: 'Shop' }], schemes: [{ id: 'scheme:apikey', label: 'API key' }, { id: 'scheme:bearer', label: 'Bearer token' }], forms: { 'scheme:bearer': [field('token')] } })

describe('the Authentications screen', () => {
  async function shown(view = auths(), tokens: object[] = []) {
    fake.answer('AuthsService.State', () => view)
    fake.answer('AuthsService.Tokens', () => tokens)
    fake.answer('AuthsService.Preview', () => ({ lines: ['X-Key: ••••'], note: '' }))
    fake.answer('AuthsService.Create', () => undefined)
    render(AuthsScreen)
    await waitFor(() => expect(fake.called('AuthsService.State')).toBe(true))
  }

  it('lists each with its kind, collection and use, and says when there are none', async () => {
    await shown()
    expect(await screen.findByText('partner')).toBeTruthy()
    // Before: a bar across the whole card said this; it is a chip beside the name now.
    expect(screen.getByText('1 request')).toBeTruthy()
    cleanup()
    fake.reset()

    await shown(auths([]))

    expect(await screen.findByText('No authentications yet')).toBeTruthy()
  })

  it('adds one of the kind whose tile was picked, under the name typed', async () => {
    // Before: the kind was chosen from a list beside the name.
    await shown(auths([]))

    await fireEvent.click(await screen.findByRole('button', { name: /API key/ }))
    await fireEvent.input(screen.getByPlaceholderText('partner-api'), { target: { value: 'billing' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Add authentication' }))

    await waitFor(() => expect(fake.callsTo('AuthsService.Create')).toEqual([['c1', 'billing', 'scheme:apikey']]))
  })

  it('asks before deleting, naming the requests that would stop sending', async () => {
    await shown()
    await screen.findByText('partner')

    await fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Delete…' }))

    expect(fake.called('AuthsService.Delete')).toBe(false)
    expect(JSON.stringify(ui.dialog)).toContain('orders/list')
  })

  it('opens one, asks for what it would send, and saves what was typed after the secret check', async () => {
    fake.answer('AuthsService.Review', () => ({ literals: [], missing: [] }))
    fake.answer('AuthsService.Save', () => undefined)
    await shown()
    await screen.findByText('partner')

    await fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
    await fireEvent.input(screen.getByDisplayValue('The partner key'), { target: { value: 'Renewed key' } })
    expect(screen.getByText('Unsaved changes')).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() => expect(fake.callsTo('AuthsService.Save')).toEqual([['c1/partner', 'Renewed key', 'scheme:apikey', { name: 'X-Key', value: '{{secret.key}}' }]]))
    expect(screen.getByRole('group', { name: 'When sent' }).textContent).toContain('X-Key: ••••')
  })

  it('says on the card whether it would work, and what a test found', async () => {
    // Before: n/a. Only a flow authentication could be tried, from inside its form.
    fake.answer('AuthsService.Status', () => [{ key: 'c1/partner', state: 'bad', text: 'key is missing' }])
    fake.answer('AuthsService.Try', () => ({ ok: false, items: [], expires: '', detail: 'the secret key has no value', tookMs: 3 }))
    await shown()
    expect(await screen.findByText('key is missing')).toBeTruthy()

    // A key has nothing to sign in to, and its button does not say it does.
    await fireEvent.click(screen.getByRole('button', { name: 'Show what it sends' }))

    expect(await screen.findByText('It did not work')).toBeTruthy()
  })

  it('offers to forget a saved sign-in, asking first', async () => {
    await shown(auths(), [{ id: 't1', label: 'Partner sign-in', status: 'expired', expired: true }])

    await fireEvent.click(await screen.findByRole('button', { name: 'Forget…' }))

    expect(fake.called('AuthsService.ForgetToken')).toBe(false)
    expect(ui.dialog).toMatchObject({ title: 'Forget this sign-in?' })
  })
})

const blueprint = (over: object = {}) => ({ key: 'b1', name: 'Retry', description: 'Sends again on a 500', tab: 'add-ons', section: 'Your hooks', builtIn: false, collection: 'c1', collectionName: 'Shop', path: 'blueprints/retry.yaml', nodes: 1, phase: 'post', steps: [{ type: 'assert', name: 'ok', detail: 'status == 200' }], ...over })
const blueprints = () => ({ blueprints: [blueprint(), blueprint({ key: 'b2', name: 'Smoke', tab: 'flows', section: 'Testing', description: 'A smoke test' })], variants: [], collections: [{ id: 'c1', label: 'Shop' }] })

describe('the Blueprints screen', () => {
  async function shown() {
    fake.answer('BlueprintsService.State', blueprints)
    render(BlueprintsScreen)
    await screen.findByRole('tab', { name: 'Add-ons' })
  }

  it('shows the add-ons of a tab with their steps, and asks before deleting one', async () => {
    await shown()

    await fireEvent.click(screen.getByRole('tab', { name: 'Add-ons' }))
    expect(await screen.findByText('Retry')).toBeTruthy()
    expect(screen.getByText('status == 200')).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Delete…' }))

    expect(fake.called('BlueprintsService.Delete')).toBe(false)
    expect(ui.dialog).toMatchObject({ title: 'Delete blueprint' })
  })

  it('opens the source to edit, keeps it open with what is wrong, and closes once saved', async () => {
    let problems = 'line 2: unknown step type'
    fake.answer('BlueprintsService.Source', () => 'name: Retry')
    fake.answer('BlueprintsService.SaveSource', () => problems)
    await shown()
    await fireEvent.click(screen.getByRole('tab', { name: 'Add-ons' }))
    await fireEvent.click(await screen.findByRole('button', { name: 'Edit…' }))

    await fireEvent.click(await screen.findByRole('button', { name: 'Save' }))
    expect(await screen.findByText('line 2: unknown step type')).toBeTruthy()
    problems = ''
    await fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() => expect(screen.queryByRole('button', { name: 'Save' })).toBeNull())
    expect(fake.callsTo('BlueprintsService.SaveSource')[0]).toEqual(['b1', 'name: Retry'])
  })

  it('cannot add to a request when there is none, and says so', async () => {
    await shown()
    await fireEvent.click(screen.getByRole('tab', { name: 'Add-ons' }))

    await fireEvent.click(await screen.findByRole('button', { name: 'Add to…' }))

    const dialog = screen.getByRole('dialog', { name: 'Add “Retry” to a request' })
    expect(within(dialog).getByText('No requests yet')).toBeTruthy()
    expect((within(dialog).getByRole('button', { name: 'Add' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('hands a flow template to the new-flow dialog', async () => {
    await shown()
    await fireEvent.click(screen.getByRole('tab', { name: 'Flows' }))

    await fireEvent.click(await screen.findByRole('button', { name: 'Use…' }))

    expect(ui.blueprint).toEqual({ collection: 'c1', folder: '', blueprint: 'b2' })
    ui.blueprint = null
  })
})
