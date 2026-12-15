// @vitest-environment happy-dom
import { cleanup, render, screen, waitFor } from '@testing-library/svelte'
import { flushSync } from 'svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { fake } from '$lib/testing/fakewails'
import ExamplesFeed from './ExamplesFeed.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const row = { collection: 'User creation', path: 'auth', badge: 'POST', shape: 'http', node: 'r:c:login', request: 'Login', saved: 2, state: 'ready' }
const empty = { rows: [], http: 0, ready: 0, missing: 0, generable: 0 }

beforeEach(() => fake.reset())
afterEach(cleanup)

describe('the replayer feed', () => {
  it('Given a request with two examples of the same status When it shows Then both chips are drawn', async () => {
    // Before: the chips were keyed by their label, so the example collection's Login (an "OK" for each of its two
    // variants) gave two equal keys and the whole Replayer tab failed to display.
    fake.answer('ExamplesService.Feed', () => ({ ...empty, rows: [{ ...row, examples: [{ label: 'OK', tone: 'ok', default: true }, { label: 'OK', tone: 'ok', default: false }] }], http: 1, ready: 1 }))

    render(ExamplesFeed)

    await waitFor(() => expect(screen.getByText('Login')).toBeTruthy())
    expect(screen.getAllByText(/^OK/)).toHaveLength(2)
  })

  it('Given the feed is open When the tree changes Then it asks Go again', async () => {
    // Before: it asked once when the tab opened, so opening the example collection afterwards left it at "0 of 0".
    fake.answer('ExamplesService.Feed', () => empty)
    render(ExamplesFeed)
    await waitFor(() => expect(fake.callsTo('ExamplesService.Feed')).toHaveLength(1))

    app.tree = { ...(app.tree ?? {}) } as typeof app.tree
    flushSync()

    await waitFor(() => expect(fake.callsTo('ExamplesService.Feed')).toHaveLength(2))
  })
})
