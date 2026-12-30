// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { compareChoice } from '$lib/env/envgroup.svelte'
import { replayerDraft } from '$lib/run/replayerdraft.svelte'
import { fake } from '$lib/testing/fakewails'
import AppearancePreview from './AppearancePreview.svelte'
import ChecksScreen from './ChecksScreen.svelte'
import EnvCompareScreen from './EnvCompareScreen.svelte'
import ReplayerScreen from './ReplayerScreen.svelte'
import WelcomeIntro from './WelcomeIntro.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts = []
  app.tree = null
  compareChoice.group = null
  replayerDraft.form = null
})
afterEach(cleanup)

const operation = (request: string, used: string[], over: object = {}) => ({ request, version: '1', used, statuses: [{ status: '200', seen: true }, { status: '404', seen: false }], undocumented: [] as string[], read: ['id'], unread: ['name'], ...over })

describe('the Checks screen', () => {
  async function shown(specs = ['api.yaml']) {
    fake.answer('ChecksService.Targets', () => [{ id: 'c1', label: 'Shop' }])
    fake.answer('ChecksService.Specs', () => specs)
    render(ChecksScreen)
    await waitFor(() => expect(fake.called('ChecksService.Specs', 'c1')).toBe(true))
  }

  it('measures coverage and shows what no flow uses, the statuses never seen and the threshold', async () => {
    fake.answer('ChecksService.Coverage', () => ({ operations: [operation('orders/get', ['smoke'], { undocumented: ['500'] }), operation('orders/delete', [])], operationsUsed: 1, operationsTotal: 2, statusesSeen: 1, statusesTotal: 4, fieldsRead: 1, fieldsTotal: 4, undocumentedStatuses: 1 }))
    await shown()

    await fireEvent.input(screen.getByRole('spinbutton'), { target: { value: '80' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Measure' }))

    expect(await screen.findByText('Measured for Shop.')).toBeTruthy()
    expect(screen.getByText('1 of 2').parentElement!.textContent).toContain('(50%)')
    expect(screen.getByText('Below 80% of operations used.')).toBeTruthy()
    expect(screen.getByRole('heading', { name: 'Not used by any flow' })).toBeTruthy()
    expect(screen.getByRole('note').textContent).toContain('Undocumented status seen: 500')
  })

  it('says why coverage could not be measured', async () => {
    fake.answer('ChecksService.Coverage', () => Promise.reject(new Error('the run history is damaged')))
    await shown()

    await fireEvent.click(screen.getByRole('button', { name: 'Measure' }))

    expect(await screen.findByText(/the run history is damaged/)).toBeTruthy()
  })

  // Before: the box was read as "Browse…" by a screen reader.
  it('compares a new description with the kept one and lists what it breaks', async () => {
    fake.answer('ChecksService.SpecChange', () => ({ spec: 'new.yaml', broken: true, breakages: [{ request: 'orders/get', version: '1', where: 'flows/smoke', reason: 'a field it reads is gone', reads: [{ expr: 'body.total', why: 'removed' }] }] }))
    await shown()

    await fireEvent.input(screen.getByRole('textbox', { name: 'New description' }), { target: { value: 'new.yaml' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Compare' }))

    expect(await screen.findByText('1 consumer would break.')).toBeTruthy()
    expect(screen.getByText('body.total')).toBeTruthy()
    expect(fake.callsTo('ChecksService.SpecChange')).toEqual([['c1', 'api.yaml', 'new.yaml']])
  })
})

describe('comparing environments', () => {
  const cell = (state: string, value = '', over: object = {}) => ({ state, value, kind: 'text', source: '', ...over })
  const compare = (envs = ['dev', 'prod']) => ({
    group: '', groups: [{ name: '', label: 'All', count: envs.length }], envs, notes: ['one file could not be read'], error: '',
    rows: [
      { name: 'base_url', differs: true, kindsDiffer: false, cells: [cell('set', 'http://dev'), cell('set', 'https://prod')] },
      { name: 'token', differs: false, kindsDiffer: false, cells: [cell('secret'), cell('secret-unset')] },
      { name: 'region', differs: false, kindsDiffer: false, cells: [cell('set', 'eu'), cell('set', 'eu')] },
    ],
  })

  it('shows each variable per environment, secrets only as set or not', async () => {
    fake.answer('EnvironmentService.Compare', () => compare())
    render(EnvCompareScreen)

    const table = await screen.findByRole('table')
    expect(within(table).getByText('http://dev')).toBeTruthy()
    expect(within(table).getByText('set')).toBeTruthy()
    expect(within(table).getByText('no value')).toBeTruthy()
    expect(screen.getByText('one file could not be read')).toBeTruthy()
    await fireEvent.click(screen.getByRole('switch', { name: 'Only what differs or has a gap' }))
    expect(within(table).queryByText('region')).toBeNull()
  })

  it('says comparing needs two when the group has one', async () => {
    fake.answer('EnvironmentService.Compare', () => compare(['dev']))
    render(EnvCompareScreen)

    expect(await screen.findByText('There is only one environment in this group')).toBeTruthy()
  })

  it('tells a failure and tries again', async () => {
    let ok = false
    fake.answer('EnvironmentService.Compare', () => (ok ? compare() : Promise.reject(new Error('no workspace'))))
    render(EnvCompareScreen)
    expect((await screen.findByRole('alert')).textContent).toContain('no workspace')

    ok = true
    await fireEvent.click(screen.getByRole('button', { name: 'Try again' }))

    expect(await screen.findByRole('table')).toBeTruthy()
  })
})

const replayer = (over: object = {}) => ({
  state: 'stopped', addr: '127.0.0.1:4010', error: '', notes: [], targets: [{ id: 'c1', label: 'Shop' }], traffic: [], recorded: { count: 0, requests: [], target: '' },
  form: { addr: '127.0.0.1:4010', latency: '', sequence: false, cors: false, strict: false, forward: '', forwardTo: '', forwardOnly: '', env: '', recordTo: 'c1', recordFolder: '', recordHar: '', faultErrorPercent: '', faultStatus: '', faultDropPercent: '', faultJitter: '' },
  ...over,
})
const call = (seq: number, path: string) => ({ seq, at: '10:00:00', method: 'GET', path, status: 200, match: 'example', request: 'orders/get', version: '1', example: 'ok', source: '', sourceNote: '', delay: '', duration: '2 ms', remote: '127.0.0.1', synthesized: false, fault: '' })

describe('the Replayer screen', () => {
  async function shown(view: object) {
    fake.answer('ReplayerService.State', () => view)
    fake.answer('ReplayerService.Preview', () => ({ targets: [], problem: '' }))
    fake.answer('ExamplesService.Feed', () => ({ rows: [], missing: 0, total: 0 }))
    render(ReplayerScreen)
    await waitFor(() => expect(screen.queryByText('Loading the replayer…')).toBeNull())
  }

  it('starts with the form as typed, and keeps faults under their tab', async () => {
    await shown(replayer())

    await fireEvent.input(screen.getByRole('textbox', { name: /Latency/ }), { target: { value: '250ms' } })
    await fireEvent.click(screen.getByRole('tab', { name: /Faults/ }))
    await fireEvent.input(screen.getByRole('textbox', { name: /Answer with an error/ }), { target: { value: '10' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Start' }))

    expect(fake.callsTo('ReplayerService.Start')[0]![0]).toMatchObject({ addr: '127.0.0.1:4010', latency: '250ms', faultErrorPercent: '10' })
  })

  it('stops a running one, and shows a call’s detail when its row is pressed', async () => {
    fake.answer('ReplayerService.Call', () => ({ captured: true, sent: { headers: [{ name: 'Accept', value: '*/*' }], body: '', truncated: false }, got: { headers: [], body: '{"n":1}', truncated: false } }))
    await shown(replayer({ state: 'running', traffic: [call(1, '/orders/7')] }))

    await fireEvent.click(screen.getByRole('button', { name: /\/orders\/7/ }))
    expect(await screen.findByText('What the caller sent')).toBeTruthy()
    expect(screen.getByText('orders/get')).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Copy as curl' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Stop' }))

    await waitFor(() => expect(fake.copied[0]).toContain('curl'))
    expect(fake.callsTo('ReplayerService.Call')).toEqual([[1]])
    expect(fake.called('ReplayerService.Stop')).toBe(true)
  })

  it('filters the calls, and says nothing matches rather than that there are none', async () => {
    await shown(replayer({ state: 'running', traffic: [call(1, '/orders'), call(2, '/users')] }))

    await fireEvent.input(screen.getByRole('searchbox', { name: 'Filter calls' }), { target: { value: 'nothing-like-it' } })

    expect(screen.queryByText('No calls yet')).toBeNull()
    expect(screen.getByText('0 of 2')).toBeTruthy()
  })

  it('says why it could not be loaded, with the command line to use instead', async () => {
    fake.answer('ReplayerService.State', () => Promise.reject(new Error('port in use')))
    render(ReplayerScreen)

    expect(await screen.findByText(/could not be loaded: port in use/)).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy()
  })
})

describe('the welcome film and the appearance preview', () => {
  it('is skipped by its button or any key', async () => {
    URL.createObjectURL ??= () => 'blob:film'
    const onskip = vi.fn()
    render(WelcomeIntro, { onend: () => {}, onskip })

    await fireEvent.keyDown(window, { key: 'Escape' })
    await fireEvent.click(screen.getByRole('button', { name: 'Skip' }))

    expect(onskip.mock.calls.length).toBeGreaterThanOrEqual(2)
    expect(screen.getByRole('img').getAttribute('alt')).toContain('Go with the flow')
  })

  it('draws a request and its answer beside the list of settings that change it', () => {
    render(AppearancePreview, { all: [{ name: 'appearance.send_button', value: 'square' }] as never })

    const figure = screen.getByRole('figure', { name: 'Preview of the settings below' })
    expect(figure.textContent).toContain('200 OK')
    expect(figure.querySelector('[data-send="square"]')).toBeTruthy()
  })
})
