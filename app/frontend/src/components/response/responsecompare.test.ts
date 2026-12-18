// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { tick } from 'svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import type { RequestView } from '$lib/app/types'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

import ResponsePane from './ResponsePane.svelte'
import { app } from '$lib/app/app.svelte'

beforeEach(() => {
  fake.reset()
  // The Actions menu and the comparison are Advanced: Simple keeps the response quiet.
  app.settings = { appearance: { view: 'advanced' } } as never
  fake.answer('RequestService.CompareIgnoring', () => ({ headers: [], body: [], bodyMode: 'json', same: true }))
  fake.answer('RequestService.CompareWith', () => ({ headers: [], body: [], bodyMode: 'json', same: true }))
})
afterEach(cleanup)

const response = { rev: 2, at: '10:00:02', title: 'Orders', code: '200', passed: true, status: 'passed', bodyJson: { id: 1 }, received: [{ kind: 'code', heading: 'Body', code: '{"id": 1}' }], sent: [], messages: [], phases: [], extracted: [], checks: [], checkResults: [], diags: [], hops: [], detail: { proto: '', encoding: '', redirects: '', rows: [] } }

/** A view of a request that was sent twice, as Go sends it: a new object for every update. */
function view(more: Record<string, unknown> = {}): RequestView {
  const exchanges = [
    { id: 2, label: '10:00:02 · 200', version: '1', current: true },
    { id: 1, label: '10:00:01 · 200', version: '1', current: false },
  ]
  return { node: 'r:A', kind: 'http', selected: '1', pipeline: [], hooks: { count: 0, passed: 0, failed: 0, waiting: 0, tone: '', builtInAt: -1 }, showsMessages: false, exchanges, response, sending: false, showingHistory: false, ...more } as unknown as RequestView
}

const asked = () => fake.calls.filter((c) => c.name === 'RequestService.CompareIgnoring' || c.name === 'RequestService.CompareWith').length

describe('the comparison behind the change marks', () => {
  it('is made once for a response, however many updates follow', async () => {
    // Before: every update to the request made it again, about eight times in one send, megabytes each time.
    const pane = render(ResponsePane, { view: view() })
    await tick()

    for (const sendPhase of ['dns', 'connect', 'waiting', 'receiving', '']) {
      await pane.rerender({ view: view({ sendPhase }) })
    }

    expect(asked()).toBe(1)
  })

  it('stays open when asked for from the menu, through updates that bring no other response', async () => {
    // Before: any update to the request, an edit of its address too, closed the comparison.
    fake.answer('RequestService.ComparePrevious', () => ({ older: '10:00:01 · 200', newer: '10:00:02 · 200', headers: [], body: [], bodyMode: 'json', same: true }))
    const pane = render(ResponsePane, { view: view() })
    await tick()
    await fireEvent.click(screen.getByRole('button', { name: /Actions/ }))
    await fireEvent.click(screen.getByText('Compare with previous'))
    await vi.waitFor(() => screen.getByText('10:00:01 · 200 → 10:00:02 · 200'))

    await pane.rerender({ view: view({ dirty: true }) })

    expect(screen.queryByText('10:00:01 · 200 → 10:00:02 · 200')).not.toBeNull()
  })
})
