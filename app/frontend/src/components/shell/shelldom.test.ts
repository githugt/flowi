// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { parseXml, pathsOf } from '$lib/code/xml'
import { fake } from '$lib/testing/fakewails'
import { FlowView, Form, IOView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import XmlNode from '../code/XmlNode.svelte'
import Severity from '../display/Severity.svelte'
import StatusIcon from '../display/StatusIcon.svelte'
import ConnectionFailed from '../response/ConnectionFailed.svelte'
import MessageDetail from '../response/MessageDetail.svelte'
import CaseEditor from '../step/CaseEditor.svelte'
import IOEditor from '../step/IOEditor.svelte'
import RowEditor from '../step/RowEditor.svelte'
import fixture from '../flow/testdata/flowview.json'
import forms from '../flow/testdata/forms.json'
import DetailsPane from './DetailsPane.svelte'
import Rail from './Rail.svelte'
import SidebarFilter from './SidebarFilter.svelte'
import TabGroupChip from './TabGroupChip.svelte'
import ToolsList from './ToolsList.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  app.settings = { appearance: { view: 'advanced' }, groups: [] } as never
  app.tabs = []
  app.active = ''
})
afterEach(cleanup)

describe('the way to the screens', () => {
  it('opens a screen from the list of tools', async () => {
    render(ToolsList)
    const tool = screen.getAllByRole('button')[0]!

    await fireEvent.click(tool)

    expect(app.active).toMatch(/^screen:/)
  })

  it('opens one from the rail shown when the sidebar is folded, and can unfold it', async () => {
    const onexpand = vi.fn()
    render(Rail, { width: 48, onexpand, onpin: () => {} })

    await fireEvent.click(screen.getByRole('button', { name: /Expand|Show the sidebar|sidebar/i }))

    expect(onexpand).toHaveBeenCalled()
  })

  it('folds and unfolds a group of tabs from its chip', async () => {
    const ontoggle = vi.fn()
    render(TabGroupChip, { group: { id: 'g1', name: 'Checkout', colour: 'teal', collapsed: true }, count: 3, ontoggle, oncontextmenu: () => {}, onpointerdown: () => {} })

    const chip = screen.getByRole('button', { name: /Checkout/ })
    expect(chip.textContent).toContain('3')
    await fireEvent.click(chip)

    expect(ontoggle).toHaveBeenCalled()
  })

  it('adds a term to the sidebar filter for each choice', async () => {
    const choices = { statuses: [], tags: [{ tag: 'smoke', count: 2 }], types: [{ id: 'http', label: 'HTTP' }], collections: [] }
    render(SidebarFilter, { query: '', choices: choices as never, x: 0, y: 0, onclose: () => {} })

    const tag = screen.getByRole('button', { name: /smoke/ })
    await fireEvent.click(tag)

    expect(tag.getAttribute('aria-pressed')).toBe('true')
  })

  it('tells what the tab in front is, in labelled values', async () => {
    fake.answer('PanelsService.Details', () => ({ kind: 'request', title: 'List orders', rows: [{ label: 'Method', value: 'GET' }, { label: 'URL', value: 'https://api.test/orders' }] }))
    app.active = 'r:1'

    render(DetailsPane)

    expect(await screen.findByText('https://api.test/orders')).toBeTruthy()
  })
})

describe('small parts that draw a value', () => {
  it('names how severe a problem is', () => {
    const { container } = render(Severity, { severity: 'error', word: true })

    expect(container.textContent?.toLowerCase()).toContain('error')
  })

  it('names a status mark for a screen reader', () => {
    const { container } = render(StatusIcon, { mark: { name: 'deprecated', label: 'Deprecated', icon: 'warn', tone: 'warn' } as never })

    expect(container.querySelector('[title], [aria-label]')).toBeTruthy()
  })

  it('draws an XML body and reports the node picked', async () => {
    const parsed = parseXml('<order><id>7</id></order>')
    if (!('root' in parsed)) throw new Error(parsed.error.message)
    const el = parsed.root
    const onpick = vi.fn()
    const { container } = render(XmlNode, { el, paths: pathsOf(el), selected: '', query: '', onpick })

    expect(container.textContent).toContain('7')
    await fireEvent.click(screen.getByRole('button', { name: /<id/ }))

    expect(onpick).toHaveBeenCalledWith(pathsOf(el).get(el.children[0]!))
  })

  it('shows one message with its headers and key', () => {
    const { container } = render(MessageDetail, { message: { direction: 'in', at: '10:00', body: '{"n":1}', key: 'order-7', headers: [{ key: 'trace', value: 'abc' }] } })

    expect(container.textContent).toContain('order-7')
    expect(container.textContent).toContain('abc')
  })

  it('says why a connection test failed and tests again', async () => {
    fake.answer('RequestService.TestConnection', () => undefined)
    render(ConnectionFailed, { node: 'r:1', info: { failed: true, target: 'db:5432', detail: 'password authentication failed' } as never })
    expect(screen.getByText(/password authentication failed/)).toBeTruthy()

    await fireEvent.click(screen.getByRole('button', { name: /Test|again/i }))

    expect(fake.called('RequestService.TestConnection', 'r:1')).toBe(true)
  })
})

describe('the small editors of the canvas', () => {
  const view = (selected: string) => {
    const v = FlowView.createFrom(structuredClone(fixture))
    v.selected = selected
    v.form = Form.createFrom(structuredClone(forms[selected as keyof typeof forms]))
    return v
  }

  it('renames an input of the flow', async () => {
    fake.answer('FlowService.SetInput', () => undefined)
    render(IOEditor, { node: 'f:1', role: 'start', index: 0, item: new IOView({ name: 'user', type: 'string', value: 'ann' } as never), x: 0, y: 0, onclose: () => {} })

    const name = screen.getByDisplayValue('user')
    await fireEvent.input(name, { target: { value: 'account' } })
    await fireEvent.change(name, { target: { value: 'account' } })

    await waitFor(() => expect(JSON.stringify(fake.callsTo('FlowService.SetInput'))).toContain('account'))
  })

  it('edits the test of a case', () => {
    render(CaseEditor, { view: view('paid'), index: 0, x: 0, y: 0, onclose: () => {} })

    expect(screen.getByRole('dialog')).toBeTruthy()
  })

  it('edits one row of a card', async () => {
    fake.answer('FlowService.SetText', () => undefined)
    render(RowEditor, { view: view('say'), row: 'value', onclose: () => {} })

    const value = screen.getByDisplayValue('done')
    await fireEvent.input(value, { target: { value: 'finished' } })
    await fireEvent.change(value, { target: { value: 'finished' } })
    await fireEvent.blur(value)

    await waitFor(() => expect(JSON.stringify(fake.calls)).toContain('finished'))
  })

})
