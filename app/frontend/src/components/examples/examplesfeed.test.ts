// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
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

// A menu is not shown until it has been measured, and a name is not computed for what is not shown: the entry is found by its words.
const entry = async (words: RegExp) => {
  await waitFor(() => expect(screen.queryAllByRole('menuitem', { hidden: true }).length).toBeGreaterThan(0))
  return screen.getAllByRole('menuitem', { hidden: true }).find((b) => words.test(b.textContent ?? ''))!
}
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

  const plan = { examples: 31, requests: 14, kept: 3, noRequest: 0, responses: [], problems: [], summary: '31 examples for 14 requests', which: '200 ×14, 400 ×9, 404 ×8', done: 'Made 31 examples for 14 requests (200 ×14, 400 ×9, 404 ×8).' }
  const described = { ...empty, rows: [{ ...row, examples: [], state: 'can_generate' }], http: 1, missing: 1, generable: 1, described: true }

  it('Given a collection with a description When the button is pressed Then the menu offers both ways with how many and which responses', async () => {
    // Before: it was one button that made one example per request, with no way to ask for the documented responses.
    fake.answer('ExamplesService.Feed', () => described)
    fake.answer('ExamplesService.PlanDocumented', () => plan)
    render(ExamplesFeed)

    await fireEvent.click(await screen.findByRole('button', { name: /Generate the 1 missing/ }))

    expect(await entry(/One per request/)).toBeTruthy()
    const documented = await entry(/One per documented response/)
    await waitFor(() => expect(documented.hasAttribute('disabled')).toBe(false))
    expect(documented.textContent).toContain('31 examples for 14 requests')
    expect(documented.textContent).toContain('200 ×14, 400 ×9, 404 ×8')
  })

  it('Given the documented responses are chosen When it is done Then Go generates them and the screen says how many were made', async () => {
    // Before: nothing here could make an example for a 400 or a 404, and nothing said how many were made.
    fake.answer('ExamplesService.Feed', () => described)
    fake.answer('ExamplesService.PlanDocumented', () => plan)
    fake.answer('ExamplesService.GenerateDocumented', () => plan)
    render(ExamplesFeed)
    await fireEvent.click(await screen.findByRole('button', { name: /Generate the 1 missing/ }))
    const documented = await entry(/One per documented response/)
    await waitFor(() => expect(documented.hasAttribute('disabled')).toBe(false))

    await fireEvent.click(documented)

    await waitFor(() => expect(fake.callsTo('ExamplesService.GenerateDocumented')).toHaveLength(1))
    expect((await screen.findByRole('status')).textContent).toContain('Made 31 examples for 14 requests')
    expect(fake.callsTo('ExamplesService.GenerateMissing')).toHaveLength(0)
  })

  it('Given the one per request way is chosen When it is done Then it still makes one example per request', async () => {
    fake.answer('ExamplesService.Feed', () => described)
    fake.answer('ExamplesService.PlanDocumented', () => plan)
    fake.answer('ExamplesService.GenerateMissing', () => 1)
    render(ExamplesFeed)
    await fireEvent.click(await screen.findByRole('button', { name: /Generate the 1 missing/ }))

    await fireEvent.click(await entry(/One per request/))

    await waitFor(() => expect(fake.callsTo('ExamplesService.GenerateMissing')).toHaveLength(1))
    expect(fake.callsTo('ExamplesService.GenerateDocumented')).toHaveLength(0)
  })

  it('Given no collection kept a description When it shows Then the button is the plain one it was and offers no menu', async () => {
    // Before and after: a request made by hand has no description to document responses.
    fake.answer('ExamplesService.Feed', () => ({ ...described, described: false }))
    render(ExamplesFeed)

    const button = await screen.findByRole('button', { name: 'Generate the 1 missing' })

    expect(button.getAttribute('aria-haspopup')).toBeNull()
    expect(fake.callsTo('ExamplesService.PlanDocumented')).toHaveLength(0)
  })

  it('Given every documented response has an example When the menu opens Then the choice is off and says why', async () => {
    fake.answer('ExamplesService.Feed', () => described)
    fake.answer('ExamplesService.PlanDocumented', () => ({ ...plan, examples: 0, requests: 0, summary: 'Every documented response already has an example', which: '' }))
    render(ExamplesFeed)

    await fireEvent.click(await screen.findByRole('button', { name: /Generate the 1 missing/ }))

    const documented = await entry(/One per documented response/)
    await waitFor(() => expect(documented.textContent).toContain('Every documented response already has an example'))
    expect(documented.hasAttribute('disabled')).toBe(true)
  })
})
