// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import CompareScreen from './CompareScreen.svelte'
import DatabaseScreen from './DatabaseScreen.svelte'
import DecoderScreen from './DecoderScreen.svelte'
import HarScreen from './HarScreen.svelte'
import SecurityScreen from './SecurityScreen.svelte'
import WebhooksScreen from './WebhooksScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts = []
  app.tree = null
})
afterEach(cleanup)

// Before: n/a. None of these screens existed.

describe('the Decoder screen', () => {
  it('reads what is typed, and forgets it on Clear', async () => {
    fake.answer('DecoderService.Read', () => ({ chips: [{ text: 'This is Base64', tone: 'sky' }], cards: [{ title: 'Text', text: 'hello', copy: 'hello' }] }))
    render(DecoderScreen)
    const box = screen.getByRole('textbox', { name: 'The value to read' }) as HTMLInputElement

    await fireEvent.input(box, { target: { value: 'aGVsbG8=' } })

    expect(await screen.findByText('This is Base64')).toBeTruthy()
    expect(fake.called('DecoderService.Read', 'aGVsbG8=')).toBe(true)
    await fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
    expect(box.value).toBe('')
    expect(screen.queryByText('This is Base64')).toBeNull()
  })
})

describe('the HAR viewer', () => {
  it('opens a file by its path and shows the call that failed', async () => {
    const row = (index: number, status: number, path: string) => ({ index, method: 'GET', status, path, left: 0, width: 1, duration: '3 ms', error: status >= 400, failed: status >= 500 })
    fake.answer('HARService.State', () => ({ open: false, summary: '', rows: [] }))
    fake.answer('HARService.Rows', () => ({ open: false, summary: '', rows: [] }))
    fake.answer('HARService.Open', () => ({ open: true, summary: 'session.har · 2 calls', rows: [row(0, 200, '/health'), row(1, 500, '/refund')] }))
    fake.answer('HARService.Detail', (index: number) => ({ index, method: 'GET', path: '/refund', url: 'https://api.example.com/refund', status: 500, statusText: '', requestHeaders: [], requestBody: '', responseHeaders: [], responseBody: '', timing: [] }))
    render(HarScreen)
    const path = await screen.findByRole('textbox', { name: 'Path of the HAR file' })

    await fireEvent.input(path, { target: { value: '/tmp/session.har' } })
    await fireEvent.submit(path.closest('form') ?? path)
    await fireEvent.keyDown(path, { key: 'Enter' })

    expect(await screen.findByText('session.har · 2 calls')).toBeTruthy()
    await waitFor(() => expect(fake.called('HARService.Detail', 1)).toBe(true))
  })
})

describe('the Compare screen', () => {
  it('opens on the two newest sends, and compares again without an ignored field', async () => {
    const choice = (name: string) => ({ ref: { kind: 'response', request: 'R1', name }, title: 'Saved send', sub: name })
    fake.answer('CompareService.Choices', () => ({ responses: [choice('new'), choice('old')], envs: [], runs: [], start: [choice('old'), choice('new')] }))
    fake.answer('CompareService.Compare', () => ({
      a: choice('old'), b: choice('new'),
      view: { rows: [{ path: 'trace_id', kind: 'changed', old: '"a"', new: '"b"', ignore: 'trace_id' }], changed: 1, onlyA: 0, onlyB: 0, ignored: 0, left: [], more: 0, keys: [], key: '', markdown: '' },
    }))
    render(CompareScreen)

    await fireEvent.click(await screen.findByRole('button', { name: 'Ignore trace_id' }))

    await waitFor(() => expect(fake.callsTo('CompareService.Compare')).toHaveLength(2))
    expect(fake.callsTo('CompareService.Compare')[1][2]).toMatchObject({ ignore: ['trace_id'] })
  })

  // Before: every row of the list was headed "Saved send", over the line that told them apart.
  it('lists saved sends by what was sent', async () => {
    const choice = (name: string) => ({ ref: { kind: 'response', request: 'R1', name }, title: 'Saved send', sub: name })
    fake.answer('CompareService.Choices', () => ({ responses: [choice('GET orders')], envs: [], runs: [], start: [] }))
    render(CompareScreen)

    await fireEvent.click(await screen.findByRole('button', { name: 'Choose side A' }))

    expect(screen.getByRole('button', { name: 'GET orders' })).toBeTruthy()
  })
})

describe('the Database browser', () => {
  it('lists the tables of the first source and shows the first rows of one', async () => {
    fake.answer('DatabaseService.Sources', () => [{ id: 's1', title: 'shop.db (SQLite)', collection: 'shop', envs: [] }])
    fake.answer('DatabaseService.Read', () => ({ note: '', tables: [{ schema: '', name: 'customers', title: 'customers', about: '39 rows', short: '39 rows', columns: [{ name: 'api_token', type: 'text', null: 'yes', keys: [] }] }] }))
    fake.answer('DatabaseService.Rows', () => ({ columns: ['api_token'], rows: [['(hidden)']] }))
    render(DatabaseScreen)

    expect(await screen.findByText('(hidden)')).toBeTruthy()
    expect(fake.callsTo('DatabaseService.Rows')[0]).toEqual(['s1', '', '', 'customers', ['api_token']])
  })
})

describe('the Security check', () => {
  it('sends the requests that only read, one at a time, and leaves out one that changes data', async () => {
    const request = (id: string, method: string, writes: boolean) => ({ id, method, path: id, address: `/${id}`, writes })
    fake.answer('SecurityService.Checks', () => [{ id: 'token', label: 'No token', column: 'No token', calls: 1 }])
    fake.answer('SecurityService.Collections', () => [{ id: 'c1', name: 'shop', envs: ['staging'], protected: ['prod'], requests: [request('orders', 'GET', false), request('refund', 'POST', true)] }])
    fake.answer('SecurityService.Check', () => ({ problem: '', cells: [{ check: 'token', verdict: 'held', why: 'It answered 401.', title: '', sent: '', got: '', canKeep: false }] }))
    render(SecurityScreen)

    await fireEvent.click(await screen.findByRole('button', { name: /Run 2 calls/ }))

    expect(await screen.findByText('held')).toBeTruthy()
    expect(fake.callsTo('SecurityService.Check').map((args) => args[1])).toEqual(['orders'])
    expect(fake.callsTo('SecurityService.Check')[0][0]).toMatchObject({ env: 'staging', writes: false })
  })

  // Before: two requests for the same method and path were two rows that read the same.
  it('names the requests that call the same path, and only those', async () => {
    const request = (id: string, address: string) => ({ id, method: 'GET', path: id, address, writes: false })
    fake.answer('SecurityService.Checks', () => [{ id: 'token', label: 'No token', column: 'No token', calls: 1 }])
    fake.answer('SecurityService.Collections', () => [{ id: 'c1', name: 'shop', envs: ['staging'], protected: [], requests: [request('listOrders', '/orders'), request('allOrders', '/orders'), request('health', '/health')] }])
    render(SecurityScreen)

    expect(await screen.findByText('listOrders')).toBeTruthy()
    expect(screen.getByText('allOrders')).toBeTruthy()
    expect(screen.queryByText('health')).toBeNull()
  })
})

describe('the Webhooks screen', () => {
  it('listens on the port shown and lists what arrived', async () => {
    fake.answer('WebhookService.Copies', () => [])
    fake.answer('WebhookService.Listening', () => ({ on: false, url: '' }))
    fake.answer('WebhookService.Listen', () => ({ on: true, url: 'http://127.0.0.1:8530/hook' }))
    fake.answer('WebhookService.Inbox', () => [{ id: 1, title: 'invoice.paid', at: '09:14:02', state: 'verified', tone: 'green' }])
    fake.answer('WebhookService.Message', () => ({ id: 1, method: 'POST', path: '/hook', why: 'The signature matches.', tone: 'green', text: 'content-type: application/json' }))
    render(WebhooksScreen)

    await fireEvent.click(screen.getByRole('radio', { name: 'Receive' }))
    await fireEvent.click(await screen.findByRole('button', { name: 'Start listening' }))

    expect(await screen.findByText('invoice.paid')).toBeTruthy()
    expect(fake.called('WebhookService.Listen', 8530)).toBe(true)
  })

  // Before: Send was greyed out with no reason, under an address field whose grey example read like a value; and a
  // GitHub delivery could not say which event it was.
  it('says what is missing before sending, and sends the GitHub event name', async () => {
    fake.answer('WebhookService.Copies', () => [])
    fake.answer('WebhookService.Listening', () => ({ on: false, url: '' }))
    fake.answer('WebhookService.Secrets', () => ['webhook_secret'])
    fake.answer('WebhookService.Send', () => ({ address: 'http://localhost/hooks', rows: [] }))
    app.tree = { selected: 'staging' } as unknown as typeof app.tree
    render(WebhooksScreen)
    await fireEvent.click(screen.getByRole('radio', { name: 'Send' }))
    await fireEvent.click(screen.getByRole('button', { name: 'GitHub' }))

    expect(screen.getByText('Type the address under To.')).toBeTruthy()
    await fireEvent.input(screen.getByRole('textbox', { name: 'To' }), { target: { value: 'http://localhost/hooks' } })
    expect(screen.getByText('Choose the signing secret.')).toBeTruthy()
    await fireEvent.input(screen.getByRole('textbox', { name: 'Event name' }), { target: { value: 'push' } })
    await fireEvent.click(await screen.findByRole('button', { name: /Choose…|Signing secret/ }))
    await fireEvent.click(await screen.findByText('webhook_secret'))
    await fireEvent.click(screen.getByRole('button', { name: /Send 1/ }))

    await waitFor(() => expect(fake.callsTo('WebhookService.Send')).toHaveLength(1))
    expect(fake.callsTo('WebhookService.Send')[0][0]).toMatchObject({ event: 'push', style: 'github' })
  })
})
