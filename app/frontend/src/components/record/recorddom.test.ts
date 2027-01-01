// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import type { RecorderView } from '$lib/app/types'
import RecordScreen from '../screens/RecordScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The recorder screen in its three states, over a fake Go: setting up, recording and reviewing.

const request = (key: string, name: string, over: object = {}) => ({
  key, method: 'GET', path: `/${name}`, name, nameFrom: '', folder: '', status: '', calls: 1, statuses: [200], examples: [200], secrets: 0,
  known: false, set: '', variation: 0, of: '', saved: null, base: false, action: '', proposed: '', why: '', ...over,
})
const view = (over: Partial<Record<keyof RecorderView, unknown>> = {}) =>
  ({
    state: 'idle', addr: '127.0.0.1:8900', error: '', form: { addr: '127.0.0.1:8900', upstream: 'https://api.test', place: 'c:1', examples: true, baseUrl: '' },
    upstreams: [{ url: 'https://api.test', requests: 3 }], places: [{ row: 'c:1', label: 'Shop', depth: 0, draft: false }], statuses: ['draft', 'ready'],
    rules: [{ id: 'preflight', label: 'Preflight calls', builtin: 'preflight', kind: '', op: '', value: '', off: false }, { id: 'r1', label: 'Path has /health', builtin: '', kind: 'path', op: 'contains', value: '/health', off: false }],
    paused: false, counts: { calls: 0, requests: 0, known: 0, ignored: 0, unsupported: 0, failed: 0, secrets: 0, dropped: 0 },
    calls: [], requests: [], ignored: [], kept: null, credentials: [], environments: ['dev'], selected: 'dev', ...over,
  }) as unknown as RecorderView

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts = []
})
afterEach(cleanup)

async function shown(v: RecorderView) {
  fake.answer('RecorderService.State', () => v)
  render(RecordScreen)
  await waitFor(() => expect(screen.queryByText('Loading the recorder…')).toBeNull())
}

describe('setting up a recording', () => {
  it('starts with the form Go gave, and leaves a rule out when its cross is pressed', async () => {
    fake.answer('RecorderService.SetRules', () => '')
    await shown(view())

    await fireEvent.click(screen.getByRole('button', { name: 'Stop ignoring: Path has /health' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Start recording' }))

    expect((fake.callsTo('RecorderService.SetRules')[0]![0] as { id: string }[]).map((r) => r.id)).toEqual(['preflight'])
    expect(fake.callsTo('RecorderService.Start')[0]![0]).toMatchObject({ addr: '127.0.0.1:8900', upstream: 'https://api.test', place: 'c:1' })
  })

  it('cannot start with no API to pass calls on to, and says why', async () => {
    await shown(view({ form: { addr: '127.0.0.1:8900', upstream: '', place: 'c:1', examples: true, baseUrl: '' } }))

    expect((screen.getByRole('button', { name: 'Start recording' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('offers the APIs the saved requests call, and takes the one pressed', async () => {
    await shown(view({ form: { addr: '127.0.0.1:8900', upstream: '', place: 'c:1', examples: true, baseUrl: '' } }))

    await fireEvent.click(screen.getByRole('button', { name: /https:\/\/api\.test/ }))

    expect((screen.getByLabelText('API to pass calls on to') as HTMLInputElement).value).toBe('https://api.test')
    expect(fake.called('RecorderService.SetForm')).toBe(true)
  })

  it('shows what was kept, with Undo, after a recording', async () => {
    await shown(view({ kept: { requests: 2, examples: 1, flows: 0, environment: '', secrets: [], secretsError: '', replaced: 1, versions: 0, scenarios: [], notes: ['one note'], undoable: true, notice: '' } }))

    expect(screen.getByText('one note')).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Undo' }))

    expect(fake.called('RecorderService.Undo')).toBe(true)
  })
})

describe('while recording', () => {
  it('pauses, stops, and says calls are waited for before any arrives', async () => {
    await shown(view({ state: 'recording' }))

    expect(screen.getByText('Waiting for calls')).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Pause' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Stop recording' }))

    expect(fake.callsTo('RecorderService.Pause')[0]).toEqual([true])
    expect(fake.called('RecorderService.Stop')).toBe(true)
  })

  it('lists what was left out and adds it back', async () => {
    await shown(view({ state: 'recording', counts: { calls: 2, requests: 0, known: 0, ignored: 2, unsupported: 0, failed: 0, secrets: 0, dropped: 0 }, ignored: [{ reason: 'Static files', rule: 'static', method: 'GET', path: '/logo.png', key: '', calls: [1, 2], statuses: [200], canAdd: true }] }))

    expect(screen.getByText('/logo.png')).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Add' }))

    expect(fake.callsTo('RecorderService.Allow')[0]).toEqual([[1, 2]])
  })
})

describe('reviewing a recording', () => {
  const calls = [{ seq: 1, at: '12:00:01', took: '3 ms', method: 'GET', path: '/orders', status: 200, state: 'kept', reason: '', request: 'k1', secrets: 0 }]
  const review = view({ state: 'review', counts: { calls: 2, requests: 2, known: 0, ignored: 0, unsupported: 0, failed: 0, secrets: 0, dropped: 0 }, requests: [request('k1', 'orders'), request('k2', 'users')], calls })

  it('keeps the ticked requests only, and not the one unticked', async () => {
    fake.answer('RecorderService.Keep', () => undefined)
    await shown(review)

    await fireEvent.click(screen.getByRole('checkbox', { name: 'Tick users' }))
    await fireEvent.click(screen.getByRole('button', { name: /^Keep 1/ }))

    await waitFor(() => expect(fake.callsTo('RecorderService.Keep')[0]).toEqual([['k1'], '', '']))
  })

  it('renames a request when its name field is left, and removes the ticked ones', async () => {
    await shown(review)

    const name = screen.getByLabelText('Name of GET /orders')
    await fireEvent.input(name, { target: { value: 'list orders' } })
    await fireEvent.blur(name)
    await fireEvent.click(screen.getByRole('button', { name: 'Remove' }))

    expect(fake.callsTo('RecorderService.Edit')[0]).toEqual([['k1'], { name: 'list orders', prefix: null, folder: null, status: null, action: null }])
    expect(fake.callsTo('RecorderService.Remove')[0]).toEqual([['k1', 'k2']])
  })

  // Before: a row opened by a click or the keyboard said "Loading…" for good; only a mouse resting on it loaded it.
  it('opens the calls behind a request and reads one when it is pressed', async () => {
    fake.answer('RecorderService.Call', (seq: number) => ({ url: `https://api.test/orders?n=${seq}`, reqHeaders: [{ name: 'Accept', value: '*/*' }], reqBody: '', resHeaders: [], resBody: '{"n":1}', truncated: false }))
    await shown(view({ state: 'review', counts: { calls: 2, requests: 1, known: 0, ignored: 0, unsupported: 0, failed: 0, secrets: 0, dropped: 0 }, requests: [request('k1', 'orders', { calls: 2 })], calls: [...calls, { ...calls[0]!, seq: 2, at: '12:00:02' }] }))

    await fireEvent.click(screen.getByRole('button', { name: /2 calls/ }))
    await fireEvent.click(screen.getByRole('button', { name: /12:00:01/ }))
    await screen.findByText('https://api.test/orders?n=1')
    await fireEvent.click(screen.getByRole('button', { name: /12:00:02/ }))

    expect(await screen.findByText('https://api.test/orders?n=2')).toBeTruthy()
    expect(screen.queryByText('Loading…')).toBeNull()
    expect(fake.callsTo('RecorderService.Call')).toEqual([[1], [2]])
  })

  it('asks before discarding, and offers to store the credentials it found', async () => {
    await shown(view({ state: 'review', requests: [request('k1', 'orders', { secrets: 1 })], credentials: ['token'], counts: { calls: 1, requests: 1, known: 0, ignored: 0, unsupported: 0, failed: 0, secrets: 1, dropped: 0 } }))

    expect((screen.getByLabelText('Store them in') as HTMLSelectElement).value).toBe('dev')
    await fireEvent.click(screen.getByRole('button', { name: 'Discard recording' }))

    expect(fake.called('RecorderService.Discard')).toBe(false)
    expect(ui.dialog).toMatchObject({ title: 'Discard this recording?' })
  })

  it('says why saving the session as a HAR file failed', async () => {
    fake.answer('RecorderService.SaveHAR', () => ({ path: '', error: 'the folder is read only' }))
    await shown(review)

    await fireEvent.click(screen.getByRole('button', { name: 'Save session as HAR' }))

    const said = await screen.findByText('the folder is read only')
    expect(within(said.parentElement!).getByText('the folder is read only')).toBeTruthy()
  })
})
