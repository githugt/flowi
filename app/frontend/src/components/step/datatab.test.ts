// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import DataTab from './DataTab.svelte'
import { registerFlowActions } from '$lib/flow/flowactions'
import type { FlowView } from '$lib/app/types'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The Data tab over a fake Go. Before: one long scroll, with the reason of a failure far below its status.

const NODE = 'flow:data'
const view = (selected: string) => ({ node: NODE, selected, run: { running: false, statuses: {} } }) as unknown as FlowView
const data = (patch: object) => ({
  step: 'pay', status: 'failed', instances: 1, duration: '40ms', size: '64 B', kind: 'request',
  input: [{ heading: '', kind: 'lines', lines: ['POST /pay'] }],
  output: [{ heading: '', kind: 'lines', lines: ['402 · 40ms'] }, { heading: 'Outcome', kind: 'lines', lines: ['Ended as failure'] }],
  tests: [], diags: [], conformance: [], takes: [{ name: 'create.id', step: 'create', value: 'o-3', known: true }], gives: [],
  head: { code: '402', text: 'Payment Required', bad: true, reason: 'card declined', phases: [], after: '' },
  ...patch,
})

beforeEach(() => fake.reset())
afterEach(cleanup)

describe('the Data tab', () => {
  it('Given a failed call Then the code and the reason lead, and the status is not said twice', async () => {
    fake.answer('FlowService.NodeData', () => data({}))
    render(DataTab, { view: view('pay') })

    await screen.findByText('card declined')

    expect(screen.getByText('402')).toBeTruthy()
    expect(screen.queryByText('402 · 40ms')).toBeNull()
    expect(screen.getByText('Ended as failure')).toBeTruthy()
  })

  it('Given the Values view Then it shows what was taken and selects the step it came from', async () => {
    fake.answer('FlowService.NodeData', () => data({}))
    render(DataTab, { view: view('pay') })

    await fireEvent.click(await screen.findByRole('tab', { name: /Values/ }))
    await fireEvent.click(screen.getByRole('button', { name: 'from create' }))

    expect(screen.getByText('o-3')).toBeTruthy()
    expect(fake.called('FlowService.Select', NODE, 'create')).toBe(true)
  })

  it('Given a step a failure kept from running Then it offers to run again from the failed step', async () => {
    fake.answer('FlowService.NodeData', () => data({ step: 'done', status: 'skipped', takes: [], head: { code: '', text: '', bad: false, reason: '', phases: [], after: 'pay' } }))
    const rerun = vi.fn()
    const off = registerFlowActions(NODE, { rerun })
    render(DataTab, { view: view('done') })

    await fireEvent.click(await screen.findByRole('button', { name: 'Re-run from pay' }))

    await waitFor(() => expect(rerun).toHaveBeenCalledWith('pay', {}))
    off()
  })
})
