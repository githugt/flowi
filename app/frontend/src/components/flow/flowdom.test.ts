// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { flowCatalogs } from '$lib/flow/flowcatalogs.svelte'
import { fake } from '$lib/testing/fakewails'
import { FlowView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import FlowEditor from './FlowEditor.svelte'
// Written by the Go test TestFlowView_Given_the_fixture_flow…: the view Go really sends for a flow with every kind of
// card, after a run in which one step failed.
import catalogs from './testdata/catalogs.json'
import fixture from './testdata/flowview.json'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(async () => {
  fake.reset()
  // The window asks for the lists every flow offers when it starts.
  fake.answer('FlowService.Catalogs', () => structuredClone(catalogs))
  await flowCatalogs.load()
  ui.toasts = []
  app.settings = { appearance: { view: 'advanced' }, groups: [] } as never
  app.tree = null
})
afterEach(cleanup)

const view = () => FlowView.createFrom(structuredClone(fixture))
const shown = () => render(FlowEditor, { view: view() })

describe('the flow editor', () => {
  it('draws a card for every step, the group and both inputs and outputs', () => {
    const { container } = shown()

    const text = container.textContent ?? ''
    for (const step of ['prepare', 'login', 'paid', 'both', 'each', 'check', 'pause', 'say', 'yes', 'no', 'item']) expect(text).toContain(step)
    expect(text).toContain('Setup')
    expect(text).toContain('Starts the basket')
    expect(text).toContain('user')
    expect(text).toContain('order')
  })

  it('says how the run went and which step it failed at', () => {
    shown()

    expect(screen.getByRole('button', { name: /Failed at login/ })).toBeTruthy()
    expect(screen.getAllByText(/1 failed/).length).toBeGreaterThan(0)
  })

  it('asks Go to run the flow', async () => {
    shown()

    // Only the editor on screen runs.
    app.active = view().node

    await fireEvent.click(screen.getByRole('button', { name: 'Run again' }))

    await waitFor(() => expect(fake.calls.map((c) => c.name).some((n) => /FlowService\.(CheckRun|Run)$/.test(n))).toBe(true))
  })

  it('adds, undoes and saves only once Edit is on', async () => {
    const v = view()
    render(FlowEditor, { view: v })
    expect(screen.queryByRole('button', { name: '+ Add step' })).toBeNull()

    await fireEvent.click(screen.getByRole('switch', { name: 'Edit' }))
    await fireEvent.click(screen.getByRole('button', { name: '+ Add step' }))

    expect(screen.getByRole('button', { name: /Undo/ })).toBeTruthy()
    const choice = catalogs.steps.find((c) => c.type === 'delay')!
    await fireEvent.click(screen.getAllByRole('option').find((e) => e.textContent?.includes(`type: ${choice.type}`))!)
    await waitFor(() => expect(fake.callsTo('FlowService.AddStepNear').length + fake.callsTo('FlowService.AddStep').length).toBe(1))
  })

  it('shows the flow as code', async () => {
    fake.answer('FlowService.Source', () => ({ flow: 'workflows:\n  - workflowId: checkout', file: 'arazzo: 1.0.1' }))
    shown()

    await fireEvent.click(screen.getByRole('radio', { name: 'Code' }))

    await waitFor(() => expect(document.body.textContent).toContain('workflowId'))
  })
})
