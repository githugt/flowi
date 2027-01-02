// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { app } from '$lib/app/app.svelte'
import { emit } from '$lib/app/bus'
import FlowTools from './FlowTools.svelte'
import type { FlowView } from '$lib/app/types'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const flow = (inputs: { key: string }[]) => ({ node: 'flow:checkout', dirty: false, form: { flow: { inputs } } }) as unknown as FlowView

const runOverData = async (inputs: string[]) => {
  fake.answer('FlowService.CheckChoices', () => ({ envs: [], overlays: [], inputs, steps: [] }))
  render(FlowTools, { view: flow(inputs.map((key) => ({ key }))) })
  app.active = 'flow:checkout'
  emit('run-over-data')
  await screen.findByRole('dialog')
}

beforeEach(() => fake.reset())
afterEach(cleanup)

describe('Run over data', () => {
  // Before: the dialog showed no rows and did not say why.
  it('Given a flow with no inputs When asked to run over data Then it says rows need an input', async () => {
    await runOverData([])

    expect(await screen.findByText(/this flow has none/)).toBeTruthy()
    expect(screen.queryByRole('textbox', { name: /Rows of data/ })).toBeNull()
  })

  it('Given a flow with an input When asked to run over data Then it offers rows headed by the input', async () => {
    await runOverData(['email'])

    const rows = (await screen.findByRole('textbox', { name: /Rows of data/ })) as HTMLTextAreaElement
    expect(rows.value).toBe('email\n')
    expect(screen.queryByText(/this flow has none/)).toBeNull()
  })
})
