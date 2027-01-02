// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setNodeUi } from '$lib/app/nodeui'
import { sectionTitle } from '$lib/request/sectiontitle'
import { fake } from '$lib/testing/fakewails'
import { AsyncInfo, DatasetInfo, GRPCInfo, RequestView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import { Async, Dataset, GRPC } from '../../../bindings/github.com/githugt/flowi/lib/model/models'
import RequestEditor from './RequestEditor.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  fake.answer('RequestService.UsedBy', () => ({ rows: [] }))
  fake.answer('RequestService.SavedValues', () => [])
  fake.answer('HooksService.Blueprints', () => [])
  fake.answer('RequestService.Settings', () => ({ rows: [], available: [] }))
  fake.answer('RequestService.FuzzPlan', () => ({ fields: [{ path: 'email', kind: 'text', tries: 8 }], planned: 8, problem: '' }))
  fake.answer('RequestService.Missing', () => ({ vars: [], environment: 'dev' }))
})
afterEach(cleanup)

const HTTP = ['Params', 'Headers', 'Body', 'Auth', 'Extract', 'Assert', 'Trace', 'Outcomes', 'Variables', 'Settings', 'Hooks', 'Schema', 'Fuzz', 'Docs', 'Code', 'Examples', 'Used by', 'Cookies']
const DATASET = ['Query', 'Values', 'Connection', 'Extract', 'Assert', 'Outcomes', 'Variables', 'Settings', 'Hooks', 'Docs', 'Code', 'Examples', 'Used by']
const GRPC_TABS = ['Message', 'Headers', 'Receive', 'Auth', 'Proto', 'Variables', 'Extract', 'Assert', 'Outcomes', 'Settings', 'Hooks', 'Schema', 'Docs', 'Code', 'Examples', 'Used by']
const ASYNC_TABS = ['Message', 'Headers', 'Receive', 'Credentials', 'Binding', 'Variables', 'Extract', 'Assert', 'Outcomes', 'Settings', 'Hooks', 'Schema', 'Docs', 'Code', 'Examples', 'Used by']

const kinds: [string, string[], object][] = [
  ['an HTTP request', HTTP, { kind: 'http', verb: 'POST', fullUrl: 'https://api.test/orders', current: { Method: 'POST', URL: 'https://api.test/orders', Headers: [{ Key: 'Accept', Value: 'application/json' }], Body: '{"a":1}' }, bodyKind: 'json' }],
  ['a database query', DATASET, { kind: 'dataset', dataset: new DatasetInfo({ block: new Dataset({ Server: 'db:5432', Driver: 'postgres', Query: 'select 1' }) }) }],
  ['a gRPC call', GRPC_TABS, { kind: 'grpc', grpc: new GRPCInfo({ block: new GRPC({ Server: 'api:443', Method: 'shop.Orders/Get' }) }) }],
  ['a Kafka message', ASYNC_TABS, { kind: 'kafka', async: new AsyncInfo({ block: new Async({ Server: 'broker:9092', Protocol: 'kafka', Channel: 'orders' }) }) }],
]

describe.each(kinds)('the editor of %s', (name, all, over) => {
  const view = () => new RequestView({ node: `n:${name}`, name: 'Orders', path: 'orders', ...over, sections: { all, main: all.slice(0, 4), simple: all.slice(0, 3), first: all[0]! } } as never)

  it.each(all)('opens its %s section', async (section) => {
    setNodeUi(`n:${name}`, { section })
    const { container } = render(RequestEditor, { view: view() })

    const tab = container.querySelector('[aria-selected="true"], [aria-current="page"], [aria-pressed="true"]')
    expect(tab?.getAttribute('aria-label') ?? tab?.textContent ?? '').toContain(sectionTitle(view().kind, section))
    expect(screen.getAllByRole('button', { name: /^(Send|Run|Publish|Call|Receive)/ }).length).toBeGreaterThan(0)
  })
})

describe('what the request editor does with what is typed', () => {
  const view = (over: object = {}) => new RequestView({ node: 'n:typed', name: 'Orders', path: 'orders', kind: 'http', verb: 'POST', fullUrl: 'https://api.test/orders', current: { Method: 'POST', URL: 'https://api.test/orders', Headers: [{ Key: 'Accept', Value: 'application/json' }], Body: '{}' }, bodyKind: 'json', sections: { all: HTTP, main: HTTP.slice(0, 4), simple: HTTP.slice(0, 3), first: 'Params' }, ...over } as never)
  beforeEach(() => setNodeUi('n:typed', { section: 'Params' }))

  it('sends the request when Send is pressed', async () => {
    fake.answer('RequestService.Send', () => undefined)
    render(RequestEditor, { view: view() })

    await fireEvent.click(screen.getByRole('button', { name: /^Send/ }))

    await waitFor(() => expect(fake.callsTo('RequestService.Send')[0]?.[0]).toBe('n:typed'))
  })

  it('gives Go the address as it is typed', async () => {
    render(RequestEditor, { view: view() })

    await fireEvent.input(screen.getByDisplayValue('https://api.test/orders'), { target: { value: 'https://api.test/pay' } })

    await waitFor(() => expect(JSON.stringify(fake.callsTo('RequestService.SetURL'))).toContain('https://api.test/pay'))
  })

  it('shows why the last send failed', () => {
    render(RequestEditor, { view: view({ sendError: 'connection refused' }) })

    expect(screen.getAllByText(/connection refused/).length).toBeGreaterThan(0)
  })
})

// Before: Alt+2 showed the second section and left the cursor in the address, so what was typed next changed the URL.
describe('opening a section with Alt and its number', () => {
  it('takes the focus out of the address', async () => {
    const view = new RequestView({ node: 'n:alt', name: 'Orders', path: 'orders', kind: 'http', verb: 'POST', fullUrl: 'https://api.test/orders', current: { Method: 'POST', URL: 'https://api.test/orders', Headers: [{ Key: 'Accept', Value: 'application/json' }], Body: '{}' }, bodyKind: 'json', sections: { all: HTTP, main: HTTP.slice(0, 4), simple: HTTP.slice(0, 3), first: 'Params' } } as never)
    const { container } = render(RequestEditor, { view })
    const address = container.querySelector<HTMLInputElement>('.url input, .url2 input')!
    address.focus()

    await fireEvent.keyDown(address, { key: '2', code: 'Digit2', altKey: true })

    await waitFor(() => expect(document.activeElement?.getAttribute('data-sec')).toBe('Headers'))
  })
})
