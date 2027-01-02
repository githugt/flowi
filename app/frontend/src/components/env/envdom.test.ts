// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { createRawSnippet } from 'svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import { EnvView, VarCardView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import EnvEditor from './EnvEditor.svelte'
import EnvOffers from './EnvOffers.svelte'
import EnvPicker from './EnvPicker.svelte'
import VariableLink from './VariableLink.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  ui.toasts = []
  ui.dialog = null
  app.tree = null
  fake.answer('EnvironmentService.Unset', () => [{ name: 'api_key', secret: true }])
  fake.answer('EnvironmentService.ShareTargets', () => [{ id: 'c1', label: 'Shop' }])
})
afterEach(cleanup)

const row = (name: string, over: object = {}) => ({ name, value: 'v', secret: false, secretSet: false, override: false, kind: '', provider: '', ref: '', ...over })
const envView = (over: object = {}) =>
  new EnvView({ node: 'e:dev', name: 'dev', rows: [row('base_url', { value: 'https://api.test' }), row('token', { secret: true, secretSet: true, value: '' })], colours: ['red'], bases: ['staging'], providers: ['op'], providersNote: '', onDisk: true, ...over } as never)

describe('the environment editor', () => {
  it('shows each variable, hides a secret value and offers what is read but not set', async () => {
    render(EnvEditor, { view: envView() })

    expect(screen.getByDisplayValue('base_url')).toBeTruthy()
    expect(screen.getByDisplayValue('https://api.test')).toBeTruthy()
    expect((screen.getByRole('checkbox', { name: 'Secret: token' }) as HTMLInputElement).checked).toBe(true)
    expect(await screen.findByRole('button', { name: /\+ api_key/ })).toBeTruthy()
  })

  it('gives Go the rows when one is added, changed or removed', async () => {
    render(EnvEditor, { view: envView() })

    await fireEvent.click(await screen.findByRole('button', { name: /\+ api_key/ }))
    await waitFor(() => expect(JSON.stringify(fake.callsTo('EnvironmentService.SetRows').at(-1))).toContain('api_key'))
  })

  // Before: onDisk says the file changed under unsaved edits, and the button needed it, so it could never be clicked.
  it('Given a saved environment When nothing changed on disk Then Share with… opens the collections', async () => {
    render(EnvEditor, { view: envView({ onDisk: false }) })

    await fireEvent.click(screen.getByRole('button', { name: 'Share with…' }))

    // The menu is drawn hidden until it is placed, which needs a real layout.
    expect((await screen.findByText('Shop')).closest('[role=menuitem]')).toBeTruthy()
  })

  it('Given unsaved edits Then Share with… waits for the save', () => {
    render(EnvEditor, { view: envView({ onDisk: false, dirty: true }) })

    expect((screen.getByRole('button', { name: 'Share with…' }) as HTMLButtonElement).disabled).toBe(true)
  })

  // Before: the chip went away with the focus, and what was typed next went nowhere.
  it('Given a variable that is not set When its chip is pressed Then its value box has the focus', async () => {
    render(EnvEditor, { view: envView() })

    await fireEvent.click(await screen.findByRole('button', { name: /\+ api_key/ }))

    await waitFor(() => {
      const box = document.activeElement as HTMLInputElement
      expect(box.closest('.row')?.querySelector<HTMLInputElement>('input[placeholder="name"]')?.value).toBe('api_key')
      expect(box.closest('.cell')).toBeTruthy()
    })
  })

  it('asks before writes once ticked, and saves only when something changed', async () => {
    fake.answer('EnvironmentService.Save', () => undefined)
    render(EnvEditor, { view: envView() })
    expect((screen.getByRole('button', { name: 'Save' }) as HTMLButtonElement).disabled).toBe(true)

    await fireEvent.click(screen.getByRole('checkbox', { name: 'Ask before writes' }))
    expect(fake.callsTo('EnvironmentService.SetProtected')).toEqual([['e:dev', true]])
    cleanup()
    render(EnvEditor, { view: envView({ dirty: true }) })
    await fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    expect(fake.callsTo('EnvironmentService.Save')).toEqual([['e:dev']])
  })

  it('says why a saved environment could not be read', () => {
    render(EnvEditor, { view: envView({ error: 'line 3: mapping values are not allowed' }) })

    expect(screen.getByText(/mapping values are not allowed/)).toBeTruthy()
  })
})

describe('the environments a collection comes with', () => {
  it('offers to add them, and stops offering after Not now', async () => {
    fake.answer('WorkspaceService.EnvironmentOffers', () => [{ collection: 'c1', name: 'Shop', environments: ['dev', 'prod'] }])
    fake.answer('WorkspaceService.ImportEnvironments', () => ['dev', 'prod'])
    render(EnvOffers)

    await fireEvent.click(await screen.findByRole('button', { name: 'Add them' }))
    expect(fake.callsTo('WorkspaceService.ImportEnvironments')).toEqual([['c1']])
    await fireEvent.click(screen.getByRole('button', { name: 'Not now' }))

    expect(screen.queryByRole('button', { name: 'Add them' })).toBeNull()
  })
})

describe('the environment picker', () => {
  const picker = (over: object = {}) => {
    const actions = { onselect: vi.fn(), onopen: vi.fn(), onpin: vi.fn(), onunpin: vi.fn(), onnew: vi.fn(), onmanage: vi.fn(), oncompare: vi.fn(), onclose: vi.fn() }
    render(EnvPicker, { x: 10, y: 10, names: ['dev', 'prod'], colours: {}, selected: 'dev', pinned: '', collection: 'Shop', ...actions, ...over })
    return actions
  }

  it('marks the one in use and picks another, or none', async () => {
    const actions = picker()
    expect(screen.getByRole('menuitemradio', { name: /dev/ }).getAttribute('aria-checked')).toBe('true')

    await fireEvent.click(screen.getByRole('menuitemradio', { name: /prod/ }))
    await fireEvent.click(screen.getByRole('menuitemradio', { name: /No environment/ }))

    expect(actions.onselect.mock.calls).toEqual([['prod'], ['']])
  })

  it('pins one to the collection and leads to managing and comparing', async () => {
    const actions = picker()

    await fireEvent.click(screen.getAllByRole('button', { name: 'Pin to Shop' })[0]!)
    await fireEvent.click(screen.getByRole('menuitem', { name: /Manage environments/ }))
    await fireEvent.click(screen.getByRole('menuitem', { name: /Compare environments/ }))

    expect(actions.onpin).toHaveBeenCalled()
    expect(actions.onmanage).toHaveBeenCalled()
    expect(actions.oncompare).toHaveBeenCalled()
  })
})

describe('the card of a variable', () => {
  const card = (over: object = {}) =>
    new VarCardView({ expr: 'env.base_url', name: 'base_url', kind: 'env', environment: 'dev', text: 'Read from the environment', value: '', set: false, canSet: true, rows: [{ environment: 'dev', state: 'missing', value: '', source: '' }, { environment: 'prod', state: 'set', value: 'https://prod', source: '' }], ...over } as never)
  const link = () => render(VariableLink, { expr: 'env.base_url', label: 'base_url: show it', children: createRawSnippet(() => ({ render: () => '<code>base_url</code>' })) })

  it('shows what each environment gives and sets the missing one', async () => {
    fake.answer('RequestService.VariableCard', () => card())
    fake.answer('RequestService.SetVariable', () => '')
    link()

    await fireEvent.click(screen.getByRole('button', { name: 'base_url: show it' }))
    const dialog = await screen.findByRole('dialog', { name: 'Variable env.base_url' })
    const table = await within(dialog).findByRole('table', { name: 'Value in each environment' })
    expect(within(table).getByText('not set')).toBeTruthy()
    expect(within(table).getByText('https://prod')).toBeTruthy()
    await fireEvent.input(within(dialog).getByRole('textbox', { name: 'Value for dev' }), { target: { value: 'http://localhost' } })
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Set' }))

    await waitFor(() => expect(fake.callsTo('RequestService.SetVariable')).toEqual([['dev', 'base_url', 'http://localhost']]))
  })
})
