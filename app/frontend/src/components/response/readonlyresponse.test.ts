// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { tick } from 'svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { callView } from '$lib/run/callview'
import type { ResponseView } from '$lib/app/types'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

import ResponsePane from './ResponsePane.svelte'
import { app } from '$lib/app/app.svelte'

beforeEach(() => {
  fake.reset()
  app.settings = { appearance: { view: 'advanced' } } as never
})
afterEach(cleanup)

const response = { rev: 2, at: '10:00:02', title: 'Login', code: '200', passed: true, status: 'passed', bodyJson: { id: 1 }, received: [{ kind: 'code', heading: 'Body', code: '{"id": 1}' }], sent: [], messages: [], phases: [], extracted: [], checks: [], checkResults: [], diags: [], hops: [], detail: { proto: '', encoding: '', redirects: '', rows: [] } } as unknown as ResponseView

describe('the response panel for a call of a run', () => {
  it('Given a request that was sent Then the panel offers its Hooks tab and the actions that act on the request', async () => {
    render(ResponsePane, { view: callView('Login', response) })
    await tick()

    expect(screen.queryByRole('tab', { name: /Hooks/ })).not.toBeNull()
    await fireEvent.click(screen.getByRole('button', { name: /Actions/ }))
    expect(screen.queryByText('Pin as example…')).not.toBeNull()
  })

  it('Given a call of a run Then it has the response, request sent, timing and network tabs and no Hooks tab', async () => {
    render(ResponsePane, { view: callView('Login', response), readonly: true })
    await tick()

    for (const name of [/Response/, /Request sent/, /Timing/, /Network/]) expect(screen.queryByRole('tab', { name })).not.toBeNull()
    expect(screen.queryByRole('tab', { name: /Hooks/ })).toBeNull()
  })

  it('Given a call of a run Then the actions that act on a request are not offered, and copying the body is', async () => {
    render(ResponsePane, { view: callView('Login', response), readonly: true })
    await tick()

    await fireEvent.click(screen.getByRole('button', { name: /Actions/ }))

    expect(screen.queryByText('Copy body')).not.toBeNull()
    for (const label of ['Pin as example…', 'Save body…', 'Compare with previous', 'Copy for a bug report']) expect(screen.queryByText(label)).toBeNull()
  })
})
