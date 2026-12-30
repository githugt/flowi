// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import { Chain, ChainStep, HooksView, RequestMatrixChoices, RequestView, RunInspectionView, StepInspectionView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import { ExampleDoc, ExampleEdit, ExampleKind, ExampleOutcome } from '../../../bindings/github.com/githugt/flowi/app/internal/vm/models'
import ExampleEditor from '../examples/ExampleEditor.svelte'
import ChainDialog from '../flow/ChainDialog.svelte'
import RunExplainer from '../flow/RunExplainer.svelte'
import VersionPicker from '../overlays/VersionPicker.svelte'
import ConnectionTest from '../request/ConnectionTest.svelte'
import GraphQLBody from '../request/GraphQLBody.svelte'
import HooksEditor from '../request/HooksEditor.svelte'
import RequestMatrix from '../request/RequestMatrix.svelte'
import ResultsPanel from './ResultsPanel.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  app.settings = { appearance: { view: 'advanced' }, groups: [] } as never
})
afterEach(cleanup)

const request = (extra: Record<string, unknown> = {}) => new RequestView({ node: 'r:1', name: 'Get order', kind: 'http', verb: 'GET', current: { Method: 'GET', URL: 'https://api.test/orders/1', Body: {} }, ...extra } as never)
const menuItem = (text: string) => waitFor(() => screen.getAllByRole('menuitem', { hidden: true }).concat(screen.queryAllByRole('menuitemradio', { hidden: true }), screen.queryAllByRole('menuitemcheckbox', { hidden: true })).find((i) => i.textContent?.includes(text)) ?? expect.fail(`no menu item ${text}`))

describe('editing an example', () => {
  const edit = () =>
    new ExampleEdit({
      doc: new ExampleDoc({ name: 'ok', title: 'An order', scenario: 'default', outcome: 'ok', body: '{"id":1}', headers: [], when: [] } as never),
      kind: new ExampleKind({ outcomes: [new ExampleOutcome({ key: 'ok', label: '200 OK', tone: 'ok', status: 200 } as never)], scenarios: ['default'], outcomeLabel: 'Status', answerTitle: 'Answer', bodyTab: 'Body', headersTab: 'Headers', defaultText: 'Use by default', tryTitle: 'Try it', savedNouns: ['send', 'sends'], fieldWord: 'Field' } as never),
      used: '',
    } as never)

  it('saves what was changed, and only then', async () => {
    fake.answer('ExamplesService.Open', edit)
    fake.answer('ExamplesService.Schema', () => ({ body: { kind: 'json' }, title: 'Response body', available: false, why: 'no examples yet', problems: [], impact: [] }))
    render(ExampleEditor, { view: request(), name: 'ok', draft: null, ondraft: () => {}, onclose: () => {} })
    const name = await screen.findByDisplayValue('An order')
    const save = screen.getByRole('button', { name: 'Save example' }) as HTMLButtonElement
    expect(save.disabled).toBe(true)

    await fireEvent.input(name, { target: { value: 'A large order' } })
    await fireEvent.change(name)
    await waitFor(() => expect(save.disabled).toBe(false))
    await fireEvent.click(save)

    expect((fake.callsTo('ExamplesService.Save')[0]![1] as { title: string }).title).toBe('A large order')
  })

  it('turns the schema learned from the examples into one that is yours', async () => {
    fake.answer('ExamplesService.Open', edit)
    fake.answer('ExamplesService.Schema', () => ({ body: { kind: 'json' }, title: 'Response body', available: true, why: '', hasSpec: false, examples: 1, saved: 0, impact: [], problems: [], specified: [], inferred: [{ path: 'id', type: 'integer', format: '', seen: 1, total: 1, required: true }] }))
    render(ExampleEditor, { view: request(), name: 'ok', draft: null, ondraft: () => {}, onclose: () => {} })

    const panel = await screen.findByRole('complementary', { name: 'Schema' })
    expect(panel.textContent).toContain('integer')
    await fireEvent.click(screen.getByRole('button', { name: 'Specify it from this…' }))

    await waitFor(() => expect(fake.callsTo('ExamplesService.Specify')[0]?.[0]).toBe('r:1'))
  })

  it('says why an example cannot be opened', async () => {
    fake.answer('ExamplesService.Open', () => {
      throw new Error('the example file is gone')
    })

    render(ExampleEditor, { view: request(), name: 'ok', draft: null, ondraft: () => {}, onclose: () => {} })

    expect(await screen.findByText(/the example file is gone/)).toBeTruthy()
  })
})

describe('explaining a failed run', () => {
  it('names the step that failed and runs again from it', async () => {
    fake.answer('FlowService.InspectStep', () => new StepInspectionView({ sent: [], received: [], checks: [{ name: 'status == 200', passed: false }], problems: ['got 500'], vars: [], outcomes: [], extracted: [] } as never))
    const inspection = new RunInspectionView({ runId: 'r9', baselineId: '', steps: [], failure: { step: 'pay', text: 'the payment was refused' }, vars: [], produced: [], verdict: { headline: 'Failed at pay', tally: '1 of 2', passed: 1, failed: 1, notRun: 0, failedSteps: ['pay'] } } as never)
    const onrerun = vi.fn()
    render(RunExplainer, { node: 'f:1', run: 'r9', inspection: inspection as never, baselineLabel: '', baselineId: '', onshow: () => {}, onrerun, onopen: () => {}, onclose: () => {} })

    expect(screen.getByText('the payment was refused')).toBeTruthy()
    expect(await screen.findByText(/status == 200/)).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Re-run from pay' }))

    expect(onrerun).toHaveBeenCalledWith('pay')
  })
})

describe('request panels that judge or change what is sent', () => {
  it('checks a connection and shows the verdict', async () => {
    render(ConnectionTest, { node: 'r:1', info: { busy: false, failed: false, target: '', detail: '' } as never })

    await fireEvent.click(screen.getByRole('button', { name: 'Check connection' }))

    expect(fake.called('RequestService.TestConnection', 'r:1')).toBe(true)
  })

  it('lays out a GraphQL query, and says why it cannot', async () => {
    const view = request({ kind: 'graphql', current: { Method: 'POST', URL: 'https://api.test/graphql', Body: { GraphQL: { Query: 'query { order { id } }', Variables: '', Operation: '' } } }, graphql: { operations: [], kind: 'query', problem: '', variablesProblem: 'variables are not JSON', getOK: false } })
    render(GraphQLBody, { view, node: 'r:1' })
    expect(screen.getByText('variables are not JSON')).toBeTruthy()

    await fireEvent.click(screen.getByRole('button', { name: 'Prettify' }))

    const sent = fake.callsTo('RequestService.SetGraphQL')[0]! as string[]
    expect(sent[1]).toBe('query')
    expect(sent[2]).toContain('\n')
  })

  it('saves edited hooks, asking first when saving would drop comments', async () => {
    fake.answer('HooksService.Save', () => 'drops-comments')
    render(HooksEditor, { view: new HooksView({ request: 'r:1', pre: '', post: '', message: '', dirty: true, blueprints: [] } as never) as never })

    await fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(ui.dialog?.title).toBe('Save and drop comments'))
    ;(ui.dialog as unknown as { done: () => void }).done()

    await waitFor(() => expect(fake.called('HooksService.SaveDroppingComments', 'r:1')).toBe(true))
  })

  it('runs a matrix over the environments ticked', async () => {
    fake.answer('RequestService.MatrixChoices', () => new RequestMatrixChoices({ envs: ['dev', 'prod'], overlays: [], names: [] }))
    render(RequestMatrix, { node: 'r:1', onclose: () => {} })
    const run = screen.getByRole('button', { name: 'Run' }) as HTMLButtonElement
    expect(run.disabled).toBe(true)

    await fireEvent.click(await screen.findByRole('checkbox', { name: 'dev' }))
    await fireEvent.click(run)

    await waitFor(() => expect(fake.callsTo('RequestService.RunMatrix')[0]![1]).toEqual([{ name: 'env', values: ['dev'] }]))
  })

  it('counts the assertions that fail on the response on screen', async () => {
    fake.answer('RequestService.TryResult', () => ({ at: '10:00', checks: [{ name: 'status == 200', verdict: 'failed' }], extracts: [], outcomes: [], taken: [] }))
    render(ResultsPanel, { view: request({ response: { status: 500, body: '{}' } }) })

    await waitFor(() => expect(screen.getByRole('status').textContent).toContain('1 of 1 assertion fails'), { timeout: 3000 })
  })

  it('picks another variant of the request', async () => {
    render(VersionPicker, { view: request({ versions: ['v1', 'v2'], versionNames: ['Small', 'Large'], default: 'v1', selected: 'v1', flowiOverlays: [] }), node: 'r:1', onmanage: () => {}, onnew: () => {} })

    await fireEvent.click(screen.getByRole('button', { name: 'Variant and scenario' }))
    await fireEvent.click(await menuItem('Large'))

    expect(fake.called('RequestService.SelectVersion', 'r:1', 'v2')).toBe(true)
  })
})

describe('building a flow from a request', () => {
  it('lists the steps the goal needs and creates the flow', async () => {
    fake.answer('CollectionService.ChainGoals', () => [])
    fake.answer('CollectionService.PlanChain', () => ({ chain: new Chain({ goal: 'orders/get', steps: [new ChainStep({ id: 'get', request: 'orders/get', node: 'r:1', name: 'Get order', method: 'GET' } as never)] } as never), collection: 'c1', collectionName: 'Shop', environment: 'dev', name: 'get-order', file: 'flows/get-order.flow.yaml', source: 'name: get-order', problems: [], blocked: '', edits: [] }))

    render(ChainDialog, { ask: { collection: 'c1', request: 'orders/get', label: 'Get order' } })

    const create = screen.getByRole('button', { name: 'Create flow' }) as HTMLButtonElement
    await waitFor(() => expect(create.disabled).toBe(false))
    await fireEvent.submit(create.form!)

    await waitFor(() => expect(fake.callsTo('CollectionService.CreateChain')[0]?.slice(0, 2)).toEqual(['c1', 'orders/get']))
  })
})
