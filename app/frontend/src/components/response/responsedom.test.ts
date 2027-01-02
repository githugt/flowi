// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { setNodeUi } from '$lib/app/nodeui'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import { RequestView, ResponseView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import ResponsePane from './ResponsePane.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  ui.toasts = []
  app.settings = { appearance: { view: 'advanced' }, groups: [] } as never
})
afterEach(cleanup)

const part = (heading: string, rows: [string, string][]) => ({ kind: 'table', heading, rows: rows.map(([key, value]) => ({ key, value })) })
const response = (over: object = {}) =>
  new ResponseView({
    rev: 1, title: '200 OK', code: '200', status: 'OK', passed: true, took: '12ms', size: '20 B', at: '10:00',
    bodyKind: 'json', bodyJson: '{"id":7,"name":"Ann"}', contentType: 'application/json',
    received: [part('Headers', [['Content-Type', 'application/json']]), part('Extracted', [['id', '7']])],
    sent: [part('Headers', [['Accept', 'application/json']])],
    ...over,
  } as never)

async function shown(tab: string, over: object = {}, viewOver: object = {}) {
  // Pretty, Tree, Raw and the like are shapes of the response tab, not tabs of their own.
  const top = ['sent', 'timing', 'network', 'messages', 'pipeline'].includes(tab)
  setNodeUi('n:resp', { respTab: top ? tab : 'received', respFormat: top ? '' : tab === 'received' ? '' : tab, respSection: 'body' } as never)
  const view = new RequestView({ node: 'n:resp', kind: 'http', verb: 'GET', response: response(over), ...viewOver } as never)
  return { view, ...render(ResponsePane, { view }) }
}

describe('the response of a send', () => {
  it('shows the status and the body as a tree', async () => {
    await shown('received')

    expect(screen.getByRole('tree', { name: 'Response body' }).textContent).toContain('Ann')
    expect(screen.getByText('200')).toBeTruthy()
  })

  it('shows the headers and what was extracted in their own sections', async () => {
    await shown('received')

    await fireEvent.click(screen.getByRole('tab', { name: /Headers/ }))
    expect(screen.getByText('Content-Type')).toBeTruthy()
    await fireEvent.click(screen.getByRole('tab', { name: /Extracted/ }))
    expect(screen.getByText('id')).toBeTruthy()
  })

  it('shows the request as it was sent', async () => {
    await shown('sent')

    expect(screen.getByText('Accept')).toBeTruthy()
  })

  // Before: a send that failed a check written in a hook said "Checks none" beside "assertion failed".
  it('Given a check in a hook failed When the response is shown Then Checks says so', async () => {
    await shown('received', { passed: false }, { hooks: { passed: 1, failed: 1, waiting: 0, builtInAt: -1 } })

    expect(screen.getByRole('button', { name: /Checks 1 failed in Hooks/ })).toBeTruthy()
    expect(screen.queryByText('none')).toBeNull()
  })

  it.each([
    ['timing', { phases: [{ name: 'connect', ms: 3 }, { name: 'wait', ms: 9 }] }, {}],
    ['network', { network: { kind: 'http', headline: 'Reused a connection', tone: 'ok', steps: [], sections: [], certs: [], note: '' } }, {}],
    ['messages', { messages: [{ direction: 'in', at: '10:00', body: '{"n":1}', key: 'k1', kind: 'text', size: 7, headers: [] }] }, { showsMessages: true }],
    ['rows', { table: { columns: ['id', 'name'], rows: [['1', 'Ann']], rowCount: 1, truncated: false } }, {}],
    ['preview', { bodyHtml: '<p>hello</p>', bodyKind: 'html' }, {}],
    ['media', { bodyKind: 'binary', bodyHex: '00000000  89 50', contentType: 'application/octet-stream' }, {}],
    ['json', {}, {}],
    ['tree', {}, {}],
    ['text', {}, {}],
    ['raw', {}, {}],
    ['pipeline', {}, { pipeline: [{ kind: 'node', title: 'check the status', state: 'passed', ms: 1 }], hooks: { passed: 1, failed: 0, waiting: 0, builtInAt: -1 } }],
  ])('opens the %s tab', async (tab, over, viewOver) => {
    await shown(tab, over, viewOver)

    const label = { timing: 'Timing', network: 'Network', messages: 'Messages', pipeline: 'Hooks' }[tab]
    if (label) expect(screen.getByRole('tab', { selected: true, name: new RegExp(label) })).toBeTruthy()
    else expect(screen.getByRole('radio', { checked: true }).textContent?.trim().length).toBeGreaterThan(0)
  })

  it('lists the rows of a query result', async () => {
    await shown('rows', { table: { columns: ['id', 'name'], rows: [['1', 'Ann']], rowCount: 1, truncated: false } })

    const grid = screen.getByRole('table')
    expect(within(grid).getByText('name')).toBeTruthy()
    expect(within(grid).getByText('Ann')).toBeTruthy()
  })

  it('shows each message that came back', async () => {
    await shown('messages', { messages: [{ direction: 'in', at: '10:00', body: 'pong-1', key: '', kind: 'text', size: 6, headers: [] }] }, { showsMessages: true })

    expect(screen.getAllByText(/pong-1/).length).toBeGreaterThan(0)
  })

  it('says what went wrong with a send that got no response', async () => {
    setNodeUi('n:resp', { respTab: 'received' } as never)
    render(ResponsePane, { view: new RequestView({ node: 'n:resp', kind: 'http', sendError: 'dial tcp: connection refused' } as never) })

    expect(screen.getAllByText(/connection refused/).length).toBeGreaterThan(0)
  })

  it('shows the likely cause with a button that applies the fix', async () => {
    fake.answer('RequestService.ApplyFix', () => undefined)
    await shown('received', { code: '401', passed: false, diagnosis: { kind: 'auth', tone: 'bad', title: 'The token was refused', sub: '', evidence: ['401 from the server'], fields: [], fixes: [{ kind: 'signin', label: 'Sign in again' }], retryAt: '', reason: '' } })

    expect(screen.getByText('The token was refused')).toBeTruthy()
    expect(screen.getByText('401 from the server')).toBeTruthy()
    expect(screen.getByRole('button', { name: /Sign in again/ })).toBeTruthy()
  })

  // Before: the cards were keyed by the step's name, so a collection hook and a request hook both named "log"
  // threw each_key_duplicate and the response pane stopped drawing.
  it('draws two hooks of the same name, and opens each on its own', async () => {
    const step = (detail: string) => ({ kind: 'node', title: 'log', detail, state: 'passed', ms: 1 })
    await shown('pipeline', {}, { pipeline: [step('collection hook'), step('request hook')], hooks: { passed: 2, failed: 0, waiting: 0, builtInAt: -1 } })

    const steps = screen.getAllByRole('button', { name: 'log' })
    expect(steps).toHaveLength(2)
    await fireEvent.click(steps[1]!)

    expect(screen.getByText('request hook')).toBeTruthy()
    expect(screen.queryByText('collection hook')).toBeNull()
  })
})
