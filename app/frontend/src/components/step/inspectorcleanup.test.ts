// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { fake } from '$lib/testing/fakewails'
import { FlowView, Form } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import fixture from '../flow/testdata/flowview.json'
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

const view = () => {
  const v = FlowView.createFrom(structuredClone(fixture))
  const form = structuredClone(forms.say) as { step: Record<string, unknown> }
  Object.assign(form.step, { id: 'undo', type: 'cleanup', params: [], call: undefined, cleanup: { with: [{ key: 'id', value: '{{nodes.create.body.id}}' }], headers: [] } })
  v.selected = 'undo'
  v.selection = ['undo']
  v.form = Form.createFrom(form)
  return v
}

describe('the panel of a Clean up step', () => {
  it('shows what the removal is sent with as rows, and sends an edited row to Go', async () => {
    // Before: one text box, and what was typed in it never reached the removal.
    fake.answer('FlowService.SetPairs', () => undefined)
    render(SidePanel, { view: view() })
    await fireEvent.click(screen.getAllByRole('tab')[0]!)

    const value = screen.getByDisplayValue('{{nodes.create.body.id}}')
    await fireEvent.input(value, { target: { value: '{{vars.made}}' } })

    await waitFor(() => expect(JSON.stringify(fake.callsTo('FlowService.SetPairs')[0])).toContain('"with",[{"key":"id","value":"{{vars.made}}"}]'))
  })
})
