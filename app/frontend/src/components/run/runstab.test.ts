// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import RunsTab from './RunsTab.svelte'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { registerFlowActions } from '$lib/flow/flowactions'
import type { FlowView, HistoryRow } from '$lib/app/types'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The Runs tab over a fake Go. Before: every run was one long line, and comparing two meant two drop-downs.

const NODE = 'flow:runs'
const view = { node: NODE, run: { running: false, error: '' } } as unknown as FlowView
const run = (patch: Partial<HistoryRow>): HistoryRow => ({ id: 'r', label: '', status: 'passed', failed: false, counted: true, day: 'Today', clock: '', took: '1 s', ms: 1000, env: '', source: 'you', who: 'you', note: 'passed', short: '', title: '', failedStep: '', at: 0, of: 0, ...patch })

beforeEach(() => {
  fake.reset()
  app.history[NODE] = [
    run({ id: 'r2', clock: '02:00', status: 'failed', failed: true, note: 'pay · 402', failedStep: 'pay', at: 4, of: 5, source: 'schedule' }),
    run({ id: 'r1', clock: '01:00' }),
  ]
  app.trends[NODE] = { trend: '', slowNote: '', bars: [], steps: {}, overview: { passed: 1, total: 2, median: '1 s', medianMs: 1000, flaky: false }, failing: { runId: 'r2', step: 'pay', name: 'pay', at: 4, of: 5, reason: '402', change: 'Passed at 01:00.', latest: 0, lastPassed: 1 } }
  fake.answer('TracingService.TraceURL', () => '')
  fake.answer('FlowService.RunTimelineOf', () => ({ steps: [], short: [] }))
  fake.answer('FlowService.CompareRuns', () => [{ step: 'pay', name: 'pay', before: 'passed', after: 'failed', gap: '', changed: true }, { step: 'login', name: 'login', before: 'passed', after: 'passed', gap: '', changed: false }])
  fake.answer('FlowService.CompareRunDetail', () => ({ steps: {}, vars: [] }))
})
afterEach(cleanup)

describe('the Runs tab', () => {
  it('Given a failing flow Then it leads with the step and re-runs it from that run', async () => {
    const rerun = vi.fn()
    const off = registerFlowActions(NODE, { rerun })
    render(RunsTab, { view })

    await fireEvent.click(screen.getByRole('button', { name: 'Re-run from pay' }))

    expect(screen.getByText('Failing at pay')).toBeTruthy()
    expect(rerun).toHaveBeenCalledWith('pay', {}, 'r2')
    off()
  })

  it('Given two runs When one is opened to compare and the other clicked Then only the steps that differ are listed, earlier first', async () => {
    render(RunsTab, { view })

    await fireEvent.click(screen.getByRole('button', { name: 'Compare' }))
    ui.menu!.items.find((i) => i.label === 'Another run…')!.run()
    await fireEvent.click(await screen.findByRole('button', { name: 'Compare the run of Today 01:00' }))

    await waitFor(() => expect(screen.getByText('1 step ended the same way.')).toBeTruthy())
    expect(fake.called('FlowService.CompareRuns', NODE, 1, 0)).toBe(true)
    expect(screen.queryByRole('cell', { name: 'login' })).toBeNull()
  })

  // Before: the only way to compare was "Compare with…", which left the next click to mean something else, unsaid.
  it('Given a run When Compare is pressed Then the usual comparisons are offered by name and one is made at once', async () => {
    render(RunsTab, { view })

    await fireEvent.click(screen.getByRole('button', { name: 'Compare' }))
    const items = ui.menu!.items
    items.find((i) => i.label === 'The last run that passed · Today 01:00')!.run()

    expect(items.map((i) => i.label)).toEqual(['The run before it · Today 01:00', 'The last run that passed · Today 01:00', 'Another run…'])
    await waitFor(() => expect(fake.called('FlowService.CompareRuns', NODE, 1, 0)).toBe(true))
  })

  // Before: "Show on canvas" did not say what was shown, or which run already was.
  it('Given a run When it is shown on the canvas Then its button offers to stop and its row is tagged', async () => {
    render(RunsTab, { view })

    await fireEvent.click(screen.getByRole('button', { name: 'Show on canvas cards' }))

    expect(await screen.findByRole('button', { name: 'Stop showing on canvas' })).toBeTruthy()
    expect(screen.getByText('on canvas')).toBeTruthy()
  })

  it('Given the Mine filter When chosen Then a scheduled run is left out', async () => {
    render(RunsTab, { view })

    await fireEvent.click(screen.getByRole('radio', { name: 'Mine' }))

    await waitFor(() => expect(screen.queryByText('02:00')).toBeNull())
    expect(screen.getByText('01:00')).toBeTruthy()
  })

  // Before: the run went at once, and the Ledger forgot what it had made and not removed without a word.
  it('Given a run that left things behind When it is cleared Then it asks first', async () => {
    app.history[NODE] = [run({ id: 'r1', clock: '01:00', owed: 2 })]
    fake.answer('FlowService.DeleteRun', () => undefined)
    render(RunsTab, { view })

    await fireEvent.contextMenu(screen.getByText('01:00'))
    ui.menu!.items.find((i) => i.label === 'Clear this run')!.run()

    expect((ui.dialog as { text?: string } | null)?.text).toContain('2 things it made and did not remove')
    expect(fake.called('FlowService.DeleteRun', NODE, 'r1')).toBe(false)
  })
})
