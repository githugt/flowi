// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { app } from '$lib/app/app.svelte'
import { ui, type ConfirmDialog } from '$lib/app/ui.svelte'
import ChangesScreen from './ChangesScreen.svelte'
import type { Review, ReviewItem } from '$lib/collection/changes'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The Changes screen mounted over a fake Go: what it says in each state, and that it offers nothing that writes to git.

const review = (patch: Partial<Review> = {}): Review => ({ state: 'ok', message: '', collection: 'Demo shop', headline: '', unborn: false, gates: [], items: [], ...patch })
const item = (patch: Partial<ReviewItem> = {}): ReviewItem => ({
  id: 'R1', kind: 'request', kindLabel: 'Request', state: 'modified', stateLabel: 'Changed', name: 'orders/create', file: 'requests/orders/create.req.yaml', oldFile: '',
  node: '', summary: 'URL changed', formatOnly: false, problem: '', changes: [], impact: [], secrets: [], ...patch,
})

const show = (r: Review) => {
  fake.answer('CollectionService.Changes', () => r)
  return render(ChangesScreen, { node: 'screen:changes:C-demo' })
}

beforeEach(() => fake.reset())
afterEach(cleanup)

describe('the Changes screen', () => {
  it('Given a collection in no repository When it opens Then it says so plainly and offers no button but Refresh', async () => {
    const { container } = show(review({ state: 'not-repository', message: 'This collection is not in a git repository, so there is no commit to compare it with.' }))

    await screen.findByText('Not in a git repository')
    expect(screen.getByText(/no commit to compare it with/)).toBeTruthy()
    expect([...container.querySelectorAll('button')].map((b) => b.textContent?.trim())).toEqual(['Refresh'])
  })

  it('Given git is missing When it opens Then it says git could not be run', async () => {
    show(review({ state: 'no-git', message: 'Flowi could not run git.' }))

    await screen.findByText('Git is not available')
  })

  it('Given nothing changed When it opens Then it shows the empty state, not an empty list', async () => {
    show(review({ headline: 'Nothing has changed since the last commit.' }))

    await screen.findByText('Nothing changed')
    expect(screen.getAllByText('Nothing has changed since the last commit.').length).toBeGreaterThan(0)
  })

  it('Given a break and a credential When it opens Then both are shown, the credential without its value', async () => {
    const r = review({
      headline: '1 change since the last commit.',
      gates: [{ level: 'fail', title: '1 possible credential in the changes', detail: 'environments/staging.yaml: variable api_key' }],
      items: [
        item({
          name: 'staging', kind: 'environment', kindLabel: 'Environment',
          changes: [{ section: 'variables', version: '', label: 'Variable added: api_key', before: '', after: 'api_key: (hidden)', detail: '' }],
          secrets: [{ level: 'high', where: 'variable api_key', why: 'The text looks like a Stripe secret key.', hint: 'Make it a secret variable.', movable: false, name: 'api_key', version: '', list: '', secret: 'api_key' }],
          impact: [{ level: 'breaks', text: 'Breaks flow Checkout.', users: [{ kind: 'flow', name: 'checkout', step: '', node: '' }] }],
        }),
      ],
    })
    const { container } = show(r)

    await screen.findByText('1 possible credential in the changes')
    expect(screen.getByText(/Likely a credential: variable api_key/)).toBeTruthy()
    expect(screen.getByText('Breaks flow Checkout.')).toBeTruthy()
    expect(screen.getByText('Breaks')).toBeTruthy()
    expect(container.textContent).toContain('api_key: (hidden)')
  })

  it('Given a changed file that cannot be read When it opens Then the problem is announced', async () => {
    show(review({ items: [item({ summary: 'The file cannot be read', problem: 'It holds conflict markers at line 4.' })] }))

    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('conflict markers'))
  })

  it('Given a file that changed only in form When it opens Then it says what is the same, in a card and not as a diff', async () => {
    const { container } = show(review({ items: [item({ formatOnly: true, summary: 'Only comments or formatting changed' })] }))

    await screen.findByText(/What the file does is the same/)
    expect(container.querySelector('pre')).toBeNull()
  })

  it('Given several changed files When one is picked in the list Then the other side reads that file, and a refresh keeps the pick', async () => {
    // Before: every file was a card in one long column; the screen is now a list of files and the changes of one.
    fake.answer('CollectionService.Changes', () =>
      review({
        headline: '2 changes since the last commit.',
        items: [
          item({ name: 'orders/create', file: 'requests/orders/create.req.yaml', summary: 'URL changed' }),
          item({ id: 'R2', name: 'login', file: 'requests/login.req.yaml', summary: 'Header added' }),
        ],
      }),
    )
    const { container } = render(ChangesScreen, { node: 'screen:changes:C-demo' })
    const files = await screen.findByRole('group', { name: 'Changed files' })
    expect(container.querySelector('h2')?.textContent).toContain('orders/create')

    await fireEvent.click(within(files).getByRole('button', { name: /login/ }))

    expect(container.querySelector('h2')?.textContent).toContain('login')
    expect(within(files).getByRole('button', { name: /login/ }).getAttribute('aria-current')).toBe('true')
    await fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))
    await waitFor(() => expect(fake.callsTo('CollectionService.Changes').length).toBe(2))
    expect(container.querySelector('h2')?.textContent).toContain('login')
  })

  it('never offers to commit, stage, revert or switch', async () => {
    const { container } = show(review({ items: [item(), item({ name: 'login', file: 'requests/login.req.yaml' })] }))

    await waitFor(() => expect(screen.getByRole('group', { name: 'Changed files' }).querySelectorAll('button').length).toBe(2))
    expect(container.textContent).not.toMatch(/\b(Commit|Stage|Revert|Reset|Discard|Checkout|Stash)\b/)
  })
})

describe('Move to secrets', () => {
  const finding = { level: 'high', where: 'header X-Api-Key (version 1)', why: 'The text looks like a Stripe secret key.', hint: 'Write {{secret.x_api_key}} here.', movable: true, name: 'X-Api-Key', version: '1', list: 'Headers', secret: 'x_api_key' }

  beforeEach(() => {
    app.tree = { name: 'Demo', folder: '', roots: [], environments: ['local'], envColours: {}, protected: [], selected: 'local' }
  })
  afterEach(() => {
    app.tree = null
    ui.dialog = null
  })

  it('Given a flagged header row When the review shows Then the button is offered, and a body field gets none', async () => {
    // Before: a flagged credential came with advice in words and nothing to press.
    show(review({ items: [item({ secrets: [finding, { ...finding, movable: false, where: 'body field password', name: 'password', list: '' }] })] }))

    await screen.findByText(/Likely a credential: header X-Api-Key/)

    expect(screen.getAllByRole('button', { name: 'Move to secrets…' })).toHaveLength(1)
  })

  it('Given the button is pressed When the person confirms Then Go moves that finding and the review is read again', async () => {
    const moved = vi.fn(() => ({ secret: 'x_api_key', environment: 'local', reference: '{{secret.x_api_key}}' }))
    fake.answer('CollectionService.MoveToSecret', moved)
    show(review({ items: [item({ secrets: [finding] })] }))
    await screen.findByText(/Likely a credential: header X-Api-Key/)
    await fireEvent.click(screen.getByRole('button', { name: 'Move to secrets…' }))

    // The question is a dialog of the shell; the screen asks it, and its answer is what runs.
    const dialog = ui.dialog
    expect(dialog?.kind).toBe('confirm')
    expect(dialog?.title).toBe('Move X-Api-Key to the secrets?')
    expect(moved).not.toHaveBeenCalled()
    ui.answer(dialog as ConfirmDialog, '', (dialog as ConfirmDialog).done)

    await waitFor(() => expect(moved).toHaveBeenCalledWith('C-demo', 'R1', '1', 'Headers', 'X-Api-Key', 'x_api_key'))
  })
})

describe('the review of changes is always reachable', () => {
  // Before: only the footer chip opened it, and the chip shows only while something differs, so a clean or non-git collection had no way in.
  it('should be opened from the palette, the collection row menu and the collection page, not only the footer chip', async () => {
    const commands = (await import('$lib/menu/commands?raw')).default as string
    const menus = (await import('$lib/menu/menus?raw')).default as string
    const page = (await import('./CollectionScreen.svelte?raw')).default as string
    const app = (await import('$lib/app/app.svelte?raw')).default as string

    expect(commands).toContain("act('review-changes'")
    expect(menus).toContain("label: 'Review changes…'")
    expect(page).toContain('Review changes…</Button>')
    expect(app).toContain("action === 'review-changes'")
  })
})
