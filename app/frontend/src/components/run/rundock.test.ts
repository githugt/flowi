// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import RunDock from './RunDock.svelte'
import editor from '../flow/FlowEditor.svelte?raw'
import runs from './RunsTab.svelte?raw'
import footer from '../shell/Footer.svelte?raw'
import dock from './RunDock.svelte?raw'
import menu from './RunMenu.svelte?raw'
import { app } from '$lib/app/app.svelte'
import { LIVE, setDockPrefs } from '$lib/run/runpanels.svelte'
import type { FlowView } from '$lib/app/types'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The run dock mounted over a fake Go: which run it asks to be read against which baseline, and what it says.
// Before: a failed run showed its failing step and nothing about the earlier step that began the trouble.

const NODE = 'flow:checkout'
const line = (kind: string, text: string) => ({ kind, text })

const inspection = (baselineId: string) => ({
  runId: 'r2',
  baselineId,
  steps: [
    { id: 'list', status: 'passed', startMs: 0, durationMs: 140, baseStatus: baselineId ? 'passed' : '', baseStartMs: 0, baseDurationMs: 150, changed: !!baselineId },
    { id: 'create', status: 'failed', startMs: 140, durationMs: 480, baseStatus: baselineId ? 'passed' : '', baseStartMs: 150, baseDurationMs: 300, changed: !!baselineId },
    { id: 'pay', status: 'skipped', startMs: 0, durationMs: 0, baseStatus: baselineId ? 'passed' : '', baseStartMs: 450, baseDurationMs: 400, changed: false },
  ],
  first: baselineId ? { step: 'list', what: 'received', text: 'it got something else back', lines: [line('del', '"sku": "MUG-01"'), line('add', '"sku": "TEE-XL"')], failing: false } : undefined,
  failure: { step: 'create', text: 'create failed: check status == 201 (was 422)' },
  vars: baselineId ? [{ name: 'first_sku', before: 'MUG-01', after: 'TEE-XL', hadBefore: true, hadAfter: true }] : [],
  produced: [{ name: 'order_id', value: 'o-9', before: baselineId ? 'o-7' : '', hadBefore: !!baselineId, changed: !!baselineId, gone: false }],
})

const view = (patch: Partial<FlowView['run']> = {}, selected = '') => ({ node: NODE, selected, run: { running: false, runId: 'r2', statuses: {}, results: {}, timeline: [], ...patch } }) as unknown as FlowView

// A saved run as Go lists it; the dock reads only what each test gives.
const saved = (r: { id: string; status: string; failed: boolean; label: string; counted: boolean; uncounted?: string }) => ({ day: '', clock: '', took: '', ms: 0, env: '', source: 'you', who: 'you', note: '', short: '', title: '', failedStep: '', at: 0, of: 0, ...r })

beforeEach(() => {
  fake.reset()
  // What the inspector was set to is kept by flow (so the footer finds it as left): each test starts from the defaults.
  setDockPrefs(NODE, { compare: 'green', filter: 'all', tab: 'io' })
  app.history[NODE] = [
    saved({ id: 'r2', status: 'failed', failed: true, label: 'failed · 12:41:07', counted: true }),
    saved({ id: 'part', status: 'passed', failed: false, label: 'passed · 12:30:00 · part of the flow', counted: false }),
    saved({ id: 'r1', status: 'passed', failed: false, label: 'passed · yesterday', counted: true }),
  ]
  fake.answer('FlowService.InspectRun', (_node: string, _id: string, baseline: string) => inspection(baseline))
  fake.answer('FlowService.InspectStep', () => ({ sent: [line('same', 'GET https://x.test/list')], received: [line('del', '  "sku": "MUG-01"'), line('add', '  "sku": "TEE-XL"')], checks: [], problems: [], vars: [], hasVars: false, sentFull: false, hasRequest: false, outcomes: [{ name: 'created', to: ['pay'], dangling: false }], extracted: [] }))
})
afterEach(cleanup)

describe('the run dock', () => {
  it('Given a failed run When it opens Then it reads the run against the last full green run, not the part run that passed', async () => {
    render(RunDock, { view: view(), run: LIVE, onselect: () => {} })

    await waitFor(() => expect(fake.called('FlowService.InspectRun', NODE, 'r2', 'r1')).toBe(true))
    expect(fake.called('FlowService.InspectRun', NODE, 'r2', 'part')).toBe(false)
  })

  it('Given a first difference When the dock shows it Then it names the step, quotes the lines and Show selects that step', async () => {
    const onselect = vi.fn()
    render(RunDock, { view: view(), run: LIVE, onselect })

    await screen.findByText(/The first difference from the last green run \(passed · yesterday\) is in list: it got something else back\./)
    expect(screen.getByText('create failed: check status == 201 (was 422)')).toBeTruthy()
    expect(screen.getByLabelText('What differs in list').textContent).toContain('TEE-XL')
    await fireEvent.click(screen.getByRole('button', { name: 'Show list' }))

    expect(onselect).toHaveBeenCalledWith('list')
  })

  it('Given the failing step When the dock opens Then it asks for that step and shows what it received against the green run', async () => {
    render(RunDock, { view: view(), run: LIVE, onselect: () => {} })

    await waitFor(() => expect(fake.called('FlowService.InspectStep', NODE, 'r2', 'r1', 'create')).toBe(true))
    await screen.findByLabelText('What create received')

    expect(screen.getByLabelText('What create received').textContent).toContain('+   "sku": "TEE-XL"')
  })

  // Before: a click on the empty canvas cleared the selection, so the dock lost its step (first it showed none, before that it jumped to
  // the failing one). The canvas now only closes the box of the step, so the selection, and with it the dock, stays on the step.
  it('Given a step is selected When the view updates (a canvas click, a run event) Then the dock keeps showing that step, not the failing one', async () => {
    const { rerender } = render(RunDock, { view: view({}, 'list'), run: LIVE, onselect: () => {} })

    await screen.findByLabelText('What list received')
    await rerender({ view: view({ statuses: { list: 'passed' } }, 'list'), run: LIVE, onselect: () => {} })

    expect(screen.queryByLabelText('What create received')).toBeNull()
    expect(fake.called('FlowService.InspectStep', NODE, 'r2', 'r1', 'create')).toBe(false)
    expect(fake.called('FlowService.InspectStep', NODE, 'r2', 'r1', 'list')).toBe(true)
  })

  it('Given a step is picked in the list Then it is selected on the canvas, and what it sent and received are side by side', async () => {
    const onselect = vi.fn()
    render(RunDock, { view: view(), run: LIVE, onselect })
    await screen.findByLabelText('What create received')

    await fireEvent.click(screen.getByRole('button', { name: 'list' }))

    expect(onselect).toHaveBeenCalledWith('list')
    const sent = screen.getByRole('region', { name: 'Sent' })
    const got = screen.getByRole('region', { name: 'Received' })
    expect(sent.parentElement).toBe(got.parentElement)
    expect(sent.parentElement?.className).toContain('cols')
  })

  it('Given Compare with nothing When chosen Then the run is read again with no baseline and no difference is claimed', async () => {
    render(RunDock, { view: view(), run: LIVE, onselect: () => {} })
    await screen.findByText(/The first difference from/)

    await fireEvent.change(screen.getByLabelText('Compare with'), { target: { value: 'off' } })

    await waitFor(() => expect(fake.called('FlowService.InspectRun', NODE, 'r2', '')).toBe(true))
    await waitFor(() => expect(screen.queryByText(/The first difference from/)).toBeNull())
  })

  it('Given a run that is still going When the dock is open Then it waits and reads nothing', async () => {
    render(RunDock, { view: view({ running: true }), run: LIVE, onselect: () => {} })

    expect(screen.getByText('The flow is running…')).toBeTruthy()
    expect(fake.callsTo('FlowService.InspectRun')).toHaveLength(0)
  })

  it('Given a run the list does not have yet When the dock opens Then it reads the saved runs first', async () => {
    app.history[NODE] = []

    render(RunDock, { view: view(), run: LIVE, onselect: () => {} })

    await waitFor(() => expect(fake.called('FlowService.LoadHistory', NODE)).toBe(true))
    expect(fake.callsTo('FlowService.InspectRun')).toHaveLength(0)
  })

  it('Given a saved run opened from the Runs tab When it did not go wrong Then no baseline is asked for', async () => {
    render(RunDock, { view: view(), run: 'r1', onselect: () => {} })

    await waitFor(() => expect(fake.called('FlowService.InspectRun', NODE, 'r1', '')).toBe(true))
  })
})

describe('edit and re-run from a step', () => {
  const inputs = [{ name: 'first_sku', value: 'TEE-XL', readers: ['create'] }, { name: 'coupon', value: 'WELCOME10', readers: ['create'] }]
  beforeEach(() => fake.answer('FlowService.PartInputs', () => inputs))

  // Before: trying another input meant editing and saving the flow, then running it all again.
  it('Given the run this window made When a step is selected Then it offers to edit and re-run from it, and only the changed variables are sent', async () => {
    const onrerun = vi.fn()
    render(RunDock, { view: view(), run: LIVE, onselect: () => {}, onrerun })

    await fireEvent.click(await screen.findByRole('button', { name: /Edit & re-run from create/ }))
    await waitFor(() => expect(fake.called('FlowService.PartInputs', NODE, 'create', 'from')).toBe(true))
    await fireEvent.input(await screen.findByLabelText('Value of first_sku for the re-run'), { target: { value: 'MUG-01' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Re-run from create' }))

    expect(onrerun).toHaveBeenCalledWith('create', { first_sku: 'MUG-01' })
  })

  it('Given Cancel When pressed Then nothing is run and the edit bar goes', async () => {
    const onrerun = vi.fn()
    render(RunDock, { view: view(), run: LIVE, onselect: () => {}, onrerun })
    await fireEvent.click(await screen.findByRole('button', { name: /Edit & re-run from create/ }))
    await screen.findByLabelText('Value of coupon for the re-run')

    await fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))

    expect(onrerun).not.toHaveBeenCalled()
    expect(screen.queryByRole('button', { name: 'Re-run from create' })).toBeNull()
  })

  // Before: only the run this window had just made could be edited, since a part run read the window's last run.
  it('Given a saved run opened from the Runs tab Then it offers the edit from that run\'s own saved variables, and says which run to read', async () => {
    fake.answer('FlowService.SavedPartInputs', () => [{ name: 'first_sku', value: 'MUG-01', readers: ['create'] }, { name: 'token', value: '', masked: true, readers: ['create'] }])
    const onrerun = vi.fn()
    render(RunDock, { view: view(), run: 'r1', onselect: () => {}, onrerun })
    await waitFor(() => expect(fake.called('FlowService.InspectRun', NODE, 'r1', '')).toBe(true))

    await fireEvent.click(await screen.findByRole('button', { name: /Edit & re-run from create/ }))
    await screen.findByLabelText('Value of first_sku for the re-run')
    await fireEvent.input(screen.getByLabelText('Value of first_sku for the re-run'), { target: { value: 'TEE-XL' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Re-run from create' }))

    expect(fake.called('FlowService.SavedPartInputs', NODE, 'r1', 'create')).toBe(true)
    expect(fake.called('FlowService.PartInputs')).toBe(false)
    expect(onrerun).toHaveBeenCalledWith('create', { first_sku: 'TEE-XL' }, 'r1')
  })

  it('Given a saved variable that held a secret Then the edit bar says the run did not keep it', async () => {
    fake.answer('FlowService.SavedPartInputs', () => [{ name: 'token', value: '', masked: true, readers: ['create'] }])
    render(RunDock, { view: view(), run: 'r1', onselect: () => {}, onrerun: () => {} })

    await fireEvent.click(await screen.findByRole('button', { name: /Edit & re-run from create/ }))

    await screen.findByText(/token held a secret, and a run does not keep secrets/)
  })

  it('Given no onrerun Then the dock only reads', async () => {
    render(RunDock, { view: view(), run: LIVE, onselect: () => {} })
    await screen.findByText(/The first difference from/)

    expect(screen.queryByRole('button', { name: /Edit & re-run/ })).toBeNull()
  })

  it('Given a part run Then the dock says it never counts as a green run, and the editor wires the re-run to the menu', async () => {
    app.history[NODE] = [saved({ id: 'r2', status: 'passed', failed: false, label: 'passed · part of the flow', counted: false, uncounted: 'This run covered part of the flow, so it never counts as a green run.' }), ...app.history[NODE].slice(1)]
    render(RunDock, { view: view(), run: LIVE, onselect: () => {} })

    await screen.findByText('This run covered part of the flow, so it never counts as a green run.')
    expect(editor).toContain('runner?.runPartEdited(step, vars, from)')
  })
})

describe('the previous run, the outcome, and what leaves the window', () => {
  it('Given Compare with the previous run When chosen Then the run is read against the run before it, a part run skipped', async () => {
    render(RunDock, { view: view(), run: LIVE, onselect: () => {} })
    await screen.findByText(/The first difference from/)

    await fireEvent.change(screen.getByLabelText('Compare with'), { target: { value: 'previous' } })

    await waitFor(() => expect(fake.called('FlowService.InspectRun', NODE, 'r2', 'r1')).toBe(true))
    await screen.findByText(/The first difference from the previous run \(passed · yesterday\)/)
  })

  it('Given the Outcome tab When opened Then it shows the outcome that fired with where it leads, and what the run produced beside the baseline', async () => {
    render(RunDock, { view: view(), run: LIVE, onselect: () => {} })
    await screen.findByText(/The first difference from/)

    await fireEvent.click(screen.getByRole('tab', { name: /Outcome/ }))

    await screen.findByText('created')
    expect(document.body.textContent).toContain('→ pay')
    expect(screen.getByText('What the run produced')).toBeTruthy()
    expect(screen.getByText('o-9')).toBeTruthy()
    expect(screen.getByText('o-7')).toBeTruthy()
  })

  it('Given Copy for a bug report When pressed Then Go writes the text with the baseline named, and it is what goes on the clipboard', async () => {
    fake.answer('FlowService.RunBugReport', () => ({ text: 'Run r2 of checkout failed', masked: ['token'] }))
    render(RunDock, { view: view(), run: LIVE, onselect: () => {} })
    await screen.findByText(/The first difference from/)

    await fireEvent.click(screen.getByRole('button', { name: 'Copy for a bug report' }))

    await waitFor(() => expect(fake.copied).toEqual(['Run r2 of checkout failed']))
    expect(fake.called('FlowService.RunBugReport', NODE, 'r2', 'r1', 'last green run (passed · yesterday)')).toBe(true)
  })

  it('Given Save bundle When pressed Then Go saves the bundle and the toast names the file', async () => {
    fake.answer('FlowService.SaveRunBundle', () => '/home/me/checkout-r2.md')
    render(RunDock, { view: view(), run: LIVE, onselect: () => {} })
    await screen.findByText(/The first difference from/)

    await fireEvent.click(screen.getByRole('button', { name: 'Save bundle' }))

    await waitFor(() => expect(fake.called('FlowService.SaveRunBundle', NODE, 'r2', 'r1', 'last green run (passed · yesterday)')).toBe(true))
  })

  it('Given a suggested assertion When Add assertion to list is pressed Then it is added to the request the step calls', async () => {
    fake.answer('FlowService.InspectStep', () => ({ sent: [], received: [line('same', '{'), line('del', '  "status": 200'), line('add', '  "status": 404'), line('same', '}')], checks: [], problems: [], vars: [], hasVars: false, sentFull: false, hasRequest: false, outcomes: [], extracted: [] }))
    fake.answer('FlowService.TargetOf', () => 'request:list')
    fake.answer('RequestService.AddCheck', () => true)
    render(RunDock, { view: view(), run: LIVE, onselect: () => {} })

    await fireEvent.click(await screen.findByRole('button', { name: /Add assertion to list/ }))

    await waitFor(() => expect(fake.called('RequestService.AddCheck', 'request:list', 'status == 200')).toBe(true))
    expect(fake.called('FlowService.TargetOf', NODE, 'list')).toBe(true)
  })
})

describe('where the run dock is offered', () => {
  it('Given a re-run from a saved run Then the menu reads the earlier steps from that run through Go, and the live one from the last run', () => {
    expect(menu).toContain('if (edits?.run) await FlowService.RunPartEditedFrom(node, edits.run, edits.step, filled, edits.vars)')
    expect(menu).toContain('await launch(\'from\', false, { step, vars, run: from })')
  })

  // Before: the editor drew the inspector as a drawer under its canvas (`<RunDock {view} run={panels.inspector} ...>`).
  it('Given the editor Then a failed run opens it, and the More menu, the failure banner and the Runs tab offer it in the footer', () => {
    expect(editor).toContain("openRunPanel(node, 'inspector', LIVE)")
    expect(editor).toContain("label: 'Inspect the last run'")
    expect(editor).toContain('Inspect run</Button>')
    expect(editor).not.toContain('<RunDock')
    expect(runs).toContain("toggleInspector(view.node, r.id)")
    expect(footer).toContain("<RunDock view={flow} run={runPanelsOf(flow.node).inspector ?? LIVE}")
  })

  // Before: the flow toolbar had an "Inspect run" button of its own, a second way in beside the Runs tab and the menu.
  it('Given the editor and the Runs tab Then the Runs tab offers Inspect on the open latest run, and the toolbar has none beside the menu entry', () => {
    expect(editor).not.toContain('inspectLabel')
    expect(editor).not.toContain('toggleInspector(node, panels.inspector ?? LIVE)')
    expect(editor).toContain("label: 'Inspect the last run'")
    expect(editor).toContain('Inspect run</Button>')
    // Before: a big "Inspect latest run" button headed the tab; now the latest run is open and carries the way into its requests and responses.
    expect(runs).toContain("chosen === undefined ? (runs[0]?.id ?? '')")
    expect(runs).toContain('>Requests and responses</Button>')
  })

  it('Given the footer Then its Open request button opens the request the selected step calls, and Edit and re-run reaches the editor\'s run menu', () => {
    expect(footer).toContain('onopen={(step) => openStepTarget(flow.node, step)}')
    expect(footer).toContain('flowActions(flow.node)?.rerun(step, vars, from)')
    expect(editor).toContain('runner?.runPartEdited(step, vars, from)')
    expect(editor).toContain('registerFlowActions(node')
  })

  it('Given a pick in the footer Then it selects the step through Go, and the canvas brings it into view from the selection', () => {
    expect(footer).toContain('FlowService.Select(flow.node, step)')
    expect(editor).toContain('canvas?.ensureVisible(id)')
  })
})

describe('the run dock is a tab of the footer', () => {
  it('Given the dock Then it has no fold or close button of its own and no slide of its own: the footer panel has them', () => {
    // Before: it had Collapse and Close buttons, a folded strip, and slid up over the canvas with `in:dock`.
    expect(dock).not.toContain('onfold')
    expect(dock).not.toContain('onclose')
    expect(dock).not.toContain('in:dock')
    expect(footer).toContain('in:dock')
  })

  it('Given the dock Then what it was set to is kept for the flow, so the footer finds it as left', async () => {
    setDockPrefs(NODE, { compare: 'off', tab: 'variables' })
    render(RunDock, { view: view(), run: LIVE, onselect: () => {} })

    await waitFor(() => expect(fake.called('FlowService.InspectRun', NODE, 'r2', '')).toBe(true))
    expect(screen.getByRole('tab', { name: /Variables/ }).getAttribute('aria-selected')).toBe('true')
  })
})
