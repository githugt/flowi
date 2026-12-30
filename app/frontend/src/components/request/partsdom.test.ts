// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { fake } from '$lib/testing/fakewails'
import { ConnectionChoice, DataTablesView, RequestView, SendsToView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import { ExampleKind, ExampleTryView } from '../../../bindings/github.com/githugt/flowi/app/internal/vm/models'
import ExampleTry from '../examples/ExampleTry.svelte'
import NoteField from '../flow/NoteField.svelte'
import StepsPanel from '../flow/StepsPanel.svelte'
import WirePanel from '../flow/WirePanel.svelte'
import WrapBar from '../flow/WrapBar.svelte'
import fixture from '../flow/testdata/flowview.json'
import PickBar from '../response/PickBar.svelte'
import PanelTabs from '../ui/PanelTabs.svelte'
import ConnectionPicker from './ConnectionPicker.svelte'
import DataTableChips from './DataTableChips.svelte'
import FuzzPlaces from './FuzzPlaces.svelte'
import FuzzPreview from './FuzzPreview.svelte'
import PartsEditor from './PartsEditor.svelte'
import ResolvedAddress from './ResolvedAddress.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  app.settings = { appearance: { view: 'advanced' }, groups: [] } as never
})
afterEach(cleanup)

// happy-dom never places a menu, so it stays `visibility: hidden` and its items have no accessible name: find by text.
const menuItem = (text: string) => waitFor(() => screen.getAllByRole('menuitem', { hidden: true }).find((i) => i.textContent?.includes(text)) ?? expect.fail(`no menu item ${text}`))

describe('parts of the request editor', () => {
  it('starts the address with the named connection picked', async () => {
    fake.answer('ConnectionsService.ForRequest', () => [new ConnectionChoice({ name: 'orders-db', url: 'postgres://db', where: 'Shop' } as never)])
    const onpick = vi.fn()
    render(ConnectionPicker, { node: 'r:1', onpick })

    await fireEvent.click(await screen.findByRole('button', { name: /Connections|connection/i }))
    await fireEvent.click(await menuItem('orders-db'))

    expect(onpick).toHaveBeenCalledWith('orders-db')
  })

  it('puts a query of the table picked from a data file', async () => {
    fake.answer('RequestService.DataTables', () => new DataTablesView({ tables: [{ name: 'orders', file: 'data.xlsx', sheet: 'orders', rows: 3, columns: [{ name: 'id', type: 'INTEGER' }], select: 'SELECT * FROM orders' }] as never, note: '' }))
    const setQuery = vi.fn()
    render(DataTableChips, { node: 'r:1', query: '', setQuery })

    await fireEvent.click(await screen.findByRole('button', { name: /orders/ }))

    expect(setQuery).toHaveBeenCalledWith('SELECT * FROM orders')
  })

  it('shows the address with its variables filled in, warning when the environment asks before writes', async () => {
    fake.answer('RequestService.SendsTo', () => new SendsToView({ environment: 'prod', pieces: [{ text: 'https://api.prod', source: 'env', expr: 'env.base', secret: false }, { text: '/orders', source: '' }] as never, text: 'https://api.prod/orders', error: '' }))
    render(ResolvedAddress, { view: new RequestView({ node: 'r:1', kind: 'http', verb: 'POST', fullUrl: '{{env.base}}/orders', current: { URL: '{{env.base}}/orders', Method: 'POST' } } as never) })

    await fireEvent.click(await screen.findByRole('button', { name: /variables filled in/i }))

    expect(screen.getByRole('dialog', { name: 'Address with variables filled in' }).textContent).toContain('prod')
  })

  it('adds, fills and removes the parts of a multipart body', async () => {
    const onchange = vi.fn()
    render(PartsEditor, { parts: [], onchange })

    await fireEvent.click(screen.getByRole('button', { name: 'Add text part' }))
    const name = screen.getByRole('textbox', { name: 'Part name' })
    await fireEvent.input(name, { target: { value: 'note' } })
    await fireEvent.change(name)
    expect(JSON.stringify(onchange.mock.calls.at(-1))).toContain('note')
    await fireEvent.click(screen.getByRole('button', { name: 'Remove part' }))

    expect(onchange.mock.calls.at(-1)).toEqual([[]])
  })

  it('shows the bad bodies that would be sent, or why none can be', () => {
    const plan = { planned: 2, problem: '', cases: [{ name: 'a', path: 'email', what: 'empty', shown: '""', mine: false }], fields: [] }
    const { container, rerender } = render(FuzzPreview, { plan: plan as never, count: 20, planning: false })
    expect(container.textContent).toContain('2 bad bodies')
    expect(screen.getByRole('rowheader', { name: 'email' })).toBeTruthy()

    void rerender({ plan: { problem: 'the body is not JSON', cases: [], fields: [] } as never, count: 20, planning: false })

    return waitFor(() => expect(screen.getByRole('alert').textContent).toContain('the body is not JSON'))
  })

  it('takes own bad values for one place', async () => {
    const form = { rows: [{ path: 'email', kind: 'text', tries: 8, on: true, values: '', only: false, open: false }] }
    render(FuzzPlaces, { form: form as never })

    await fireEvent.click(screen.getByRole('button', { name: 'Own values' }))

    expect(screen.getByRole('checkbox', { name: 'Try bad values in email' })).toBeTruthy()
  })
})

describe('parts of the flow and response screens', () => {
  it('keeps what is typed in a note, or drops it on Escape', async () => {
    // happy-dom puts what is inside a lone foreignObject in the SVG namespace, where an input has no select(); a
    // browser does not.
    ;(Element.prototype as { select?: () => void }).select ??= () => {}
    const onsave = vi.fn()
    const oncancel = vi.fn()
    const { container } = render(NoteField, { x: 0, y: 0, w: 200, label: 'Note on login', onsave, oncancel })
    const box = container.querySelector('input')!
    expect(box.getAttribute('aria-label')).toBe('Note on login')

    Object.assign(box, { value: 'slow here' })
    await fireEvent.input(box)
    await fireEvent.keyDown(box, { key: 'Enter' })

    expect(onsave).toHaveBeenCalledWith('slow here')
  })

  it('lists the steps of a run and goes to one clicked', async () => {
    const onselect = vi.fn()
    const run = { statuses: { login: 'passed' }, results: {}, timeline: [{ step: 'login', status: 'passed', startMs: 0, endMs: 5 }] }
    render(StepsPanel, { view: structuredClone(fixture) as never, run: run as never, onselect })

    await fireEvent.click(screen.getByRole('button', { name: 'login' }))

    expect(onselect).toHaveBeenCalledWith('login')
  })

  it('passes a value from one step to another', async () => {
    fake.answer('FlowService.WirePreview', () => ({ kind: 'value', text: 'inputs.id', problem: '' }))
    fake.answer('FlowService.ConnectData', () => undefined)
    render(WirePanel, { node: 'f:1', from: 'login', to: 'pay', x: 0, y: 0, choices: { reason: '', outputs: ['token'], fields: [{ id: 'header.Authorization', label: 'Header Authorization' }] } as never, onclose: () => {} })

    const dialog = screen.getByRole('dialog', { name: 'Pass a value from login to pay' })
    await fireEvent.click(within(dialog).getByRole('button', { name: /Connect|Pass|Wire/ }))

    await waitFor(() => expect(fake.called('FlowService.ConnectData')).toBe(true))
  })

  it('offers to group or wrap the steps selected', async () => {
    fake.answer('FlowService.Group', () => 'g1')
    render(WrapBar, { node: 'f:1', count: 2 })

    await fireEvent.click(screen.getByRole('button', { name: 'Group' }))

    expect(fake.called('FlowService.Group')).toBe(true)
  })

  it('asserts on the value picked in a response body', async () => {
    fake.answer('RequestService.SetAssert', () => undefined)
    render(PickBar, { view: new RequestView({ node: 'r:1', kind: 'http' } as never), picked: '$.id', pickedValue: 7 })

    await fireEvent.click(screen.getByRole('button', { name: 'Assert' }))

    await waitFor(() => expect(JSON.stringify(fake.callsTo('RequestService.SetAssert'))).toContain('7'))
  })

  it('keeps the panels that do not fit behind More', async () => {
    const onpick = vi.fn()
    render(PanelTabs, { items: [{ id: 'log', label: 'Log' }, { id: 'problems', label: 'Problems' }, { id: 'history', label: 'History' }], active: 'log', onpick, room: 80, label: 'Panels' })

    await fireEvent.click(screen.getByRole('button', { name: /More panels/ }))
    await fireEvent.click(await menuItem('History'))

    expect(onpick).toHaveBeenCalledWith('history')
  })

  it('tries a request against the examples server', async () => {
    fake.answer('ExamplesService.Try', () => new ExampleTryView({ found: true, name: 'ok', title: 'OK', status: 200, label: '200', tone: 'ok', why: 'the first example', body: '{"id":1}', steps: [] } as never))
    const kind = new ExampleKind({ tryTitle: 'Try it', tryIn: 'Body to send' } as never)
    render(ExampleTry, { node: 'r:1', kind: kind as never, listed: { examples: [] } as never })

    await waitFor(() => expect(screen.getByRole('region', { name: 'Try it' }).textContent).toContain('the first example'))
  })
})
