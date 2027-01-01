// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import FlowTools from './FlowTools.svelte'
import type { FlowView } from '$lib/app/types'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const view = { node: 'flow:checkout', dirty: false, form: { flow: { inputs: [] } } } as unknown as FlowView

const check = async (result: { failing: boolean; incomplete: boolean; runStatus: string }) => {
  fake.answer('FlowService.CheckDrift', () => ({ requests: [], ci: 'flowi drift checkout', ...result }))
  render(FlowTools, { view })
  await fireEvent.click(screen.getByRole('button', { name: /analy|tools|more/i }))
  await fireEvent.click(await screen.findByText('Check drift…'))
  await fireEvent.click(await screen.findByRole('button', { name: 'Run and compare' }))
}

beforeEach(() => {
  fake.reset()
  fake.answer('FlowService.CheckChoices', () => ({ envs: [], overlays: [], inputs: [], steps: [] }))
})
afterEach(cleanup)

describe('the drift check verdict', () => {
  // Before: with the API down there was nothing to compare, so the panel said the check passed.
  it('Given a run that did not pass When nothing drifted Then it says the check is incomplete, not passed', async () => {
    await check({ failing: false, incomplete: true, runStatus: 'error' })

    expect(await screen.findByText(/This check is incomplete/)).toBeTruthy()
    expect(screen.queryByText('This check passes.')).toBeNull()
  })

  it('Given a run that passed When nothing drifted Then it says the check passes', async () => {
    await check({ failing: false, incomplete: false, runStatus: 'passed' })

    expect(await screen.findByText('This check passes.')).toBeTruthy()
  })
})
