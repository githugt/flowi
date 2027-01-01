// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { typeLabel } from '$lib/canvas/card'
import { fake } from '$lib/testing/fakewails'
import { FlowView, Form } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import fixture from '../flow/testdata/flowview.json'
// Both written by the Go tests in app/internal/bridge/flow_fixture_test.go: what Go sends for each step of the flow.
import forms from '../flow/testdata/forms.json'
import SidePanel from './SidePanel.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  app.settings = { appearance: { view: 'advanced' }, groups: [] } as never
  app.tree = null
})
afterEach(cleanup)

type Step = keyof typeof forms
const view = (step: Step) => {
  const v = FlowView.createFrom(structuredClone(fixture))
  v.selected = step
  v.selection = [step]
  v.form = Form.createFrom(structuredClone(forms[step]))
  return v
}

describe('the step panel', () => {
  it.each(Object.keys(forms) as Step[])('shows the %s step with its values', async (step) => {
    const { container } = render(SidePanel, { view: view(step) })

    await fireEvent.click(screen.getAllByRole('tab')[0]!)

    const shown = (container.textContent ?? '') + [...container.querySelectorAll('input, textarea')].map((e) => (e as HTMLInputElement).value).join(' ')
    expect(shown).toContain(step)
    const data = forms[step].step as { type: string; params?: { value: string }[] }
    expect(screen.getByRole('tab', { name: new RegExp(`^${typeLabel(data.type)}`) })).toBeTruthy()
    for (const p of data.params ?? []) if (p.value) expect(shown).toContain(p.value)
  })

  it('has tabs for the step, its data and the saved runs', async () => {
    render(SidePanel, { view: view('login') })

    const tabs = screen.getAllByRole('tab').map((t) => t.textContent ?? '')

    expect(tabs.length).toBeGreaterThanOrEqual(3)
    for (const tab of screen.getAllByRole('tab')) await fireEvent.click(tab)
  })

  it('sends a renamed step to Go', async () => {
    fake.answer('FlowService.Rename', () => undefined)
    render(SidePanel, { view: view('say') })

    // The tab chosen last is kept: go to the step's own.
    await fireEvent.click(screen.getAllByRole('tab')[0]!)

    await fireEvent.click(screen.getByRole('tab', { name: /^Name/ }))
    const name = screen.getByRole('textbox', { name: 'Id' })
    await fireEvent.input(name, { target: { value: 'announce' } })
    await fireEvent.blur(name)

    await waitFor(() => expect(fake.callsTo('FlowService.Rename')[0]).toContain('announce'))
  })
})
