// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import OutputDock from './OutputDock.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => fake.reset())
afterEach(cleanup)

describe('what a skipped step did', () => {
  // Before: "It ran, but made no output" under a step that did not run.
  it('says it did not run', async () => {
    fake.answer('FlowService.NodeData', () => ({ kind: 'set', status: 'skipped', input: [], output: [], tests: [], diags: [], messages: [], conformance: [], duration: '', size: '', instances: 0, failed: false, table: null }))
    const view = { node: 'n:flow', run: { statuses: { pay: 'skipped' }, running: false } } as never

    render(OutputDock, { view, step: 'pay', onpin: () => {} })

    expect(await screen.findByText('It was skipped, so it did not run.')).toBeTruthy()
  })
})
