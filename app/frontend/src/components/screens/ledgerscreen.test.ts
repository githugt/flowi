// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import type { LedgerView } from '$lib/app/types'
import LedgerScreen from './LedgerScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const entry = (label: string, state = 'pending', removable = true, detail = '', index = 0) => ({ index, label, request: 'orders/delete', with: `id=${label}`, state, detail, removable })
const run = (entries = [entry('order o-1')]) => ({ run: 'r1', flow: 'F1', flowName: 'Checkout', env: 'staging', at: '2026-12-28 10:00', ago: '2 h ago', entries, removable: entries.some((e) => e.removable) })
const view = (runs = [run()]): LedgerView => ({ scopes: [{ scope: 'C1', label: 'Demo shop', runs, error: '' }] })

beforeEach(() => {
  fake.reset()
  fake.answer('LedgerService.State', () => view())
})
afterEach(cleanup)

describe('the Ledger screen', () => {
  const two = () => view([run([entry('order o-1', 'failed', true, 'the server answered 500', 0), entry('order o-2', 'pending', true, '', 1)])])
  const listed = async () => {
    render(LedgerScreen)
    await waitFor(() => expect(screen.getByText('order o-1')).toBeTruthy())
  }
  const remove = () => screen.getByRole('button', { name: /^Remove \d/ }) as HTMLButtonElement
  const answer = () => {
    if (ui.dialog?.kind === 'confirm') ui.dialog.done()
  }

  it('lists each thing left behind, with why it is there and which run made it', async () => {
    fake.answer('LedgerService.State', two)

    await listed()

    expect(screen.getByText('Removal failed')).toBeTruthy()
    expect(screen.getByText('Kept on purpose')).toBeTruthy()
    expect(screen.getByText('the server answered 500')).toBeTruthy()
    expect(screen.getByText('orders/delete (id=order o-2)')).toBeTruthy()
    expect(screen.getAllByText('Checkout · 2 h ago').length).toBe(2)
  })

  it('says nothing was left behind when the ledger is empty', async () => {
    fake.answer('LedgerService.State', () => view([]))

    render(LedgerScreen)

    await waitFor(() => expect(screen.getByText('Nothing left behind')).toBeTruthy())
  })

  it('does not offer to remove an entry that holds a secret', async () => {
    // Before: n/a. A saved run masks the secret, so sending it would send the mask.
    fake.answer('LedgerService.State', () => view([run([entry('order o-1', 'pending', false)])]))

    await listed()

    expect((screen.getByRole('checkbox', { name: 'Remove order o-1' }) as HTMLInputElement).disabled).toBe(true)
    expect(screen.getByText('Cannot remove')).toBeTruthy()
    expect(remove().disabled).toBe(true)
  })

  it('shows an error Go gave for a collection whose runs could not be read', async () => {
    fake.answer('LedgerService.State', () => ({ scopes: [{ scope: 'C1', label: 'Demo shop', runs: [], error: 'reading the saved runs: permission denied' }] }))

    render(LedgerScreen)

    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('permission denied'))
  })

  it('asks before it changes data on a server, then removes what is ticked and reads the ledger again', async () => {
    fake.answer('LedgerService.State', two)
    fake.answer('LedgerService.Clean', () => ({ removed: 1, failed: 0, skipped: 0, problems: [], error: '' }))
    await listed()

    // Before: a run's leftovers could only be removed all at once.
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Remove order o-1' }))
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Remove order o-2' }))
    await fireEvent.click(remove())

    // Before: n/a. Removal changes data on the server, so nothing is sent until the dialog is answered.
    expect(fake.callsTo('LedgerService.Clean')).toHaveLength(0)
    expect(ui.dialog?.kind).toBe('confirm')
    answer()
    await waitFor(() => expect(fake.callsTo('LedgerService.Clean')).toHaveLength(1))
    expect(fake.callsTo('LedgerService.Clean')[0]).toEqual(['C1', 'F1', 'r1', [1]])
    await waitFor(() => expect(fake.callsTo('LedgerService.State').length).toBeGreaterThan(1))
  })

  it('ticks only a removal that failed, and says when the choice includes data kept on purpose', async () => {
    // Before: everything removable started ticked, so data kept on purpose was deleted along with the leftovers.
    fake.answer('LedgerService.State', two)
    await listed()
    const box = (name: string) => screen.getByRole('checkbox', { name }) as HTMLInputElement

    expect(box('Remove order o-1').checked).toBe(true)
    expect(box('Remove order o-2').checked).toBe(false)
    await fireEvent.click(box('Remove order o-2'))
    await fireEvent.click(remove())

    expect(ui.dialog?.kind === 'confirm' && JSON.stringify(ui.dialog)).toContain('1 of them was kept on purpose')
    answer()
  })

  it('removes only what the filter shows', async () => {
    // Before: n/a. Nothing that is off screen may be sent.
    fake.answer('LedgerService.State', two)
    fake.answer('LedgerService.Clean', () => ({ removed: 1, failed: 0, skipped: 0, problems: [], error: '' }))
    await listed()

    await fireEvent.click(screen.getByText('Failed 1'))
    expect(screen.queryByText('order o-2')).toBeNull()
    await fireEvent.click(remove())
    answer()

    await waitFor(() => expect(fake.callsTo('LedgerService.Clean')[0]).toEqual(['C1', 'F1', 'r1', [0]]))
  })

  it('shows a removal that failed as an error and keeps the entry listed', async () => {
    fake.answer('LedgerService.State', () => view([run([entry('order o-1', 'failed')])]))
    fake.answer('LedgerService.Clean', () => ({ removed: 0, failed: 1, skipped: 0, problems: ['order o-1: the server answered 500'], error: '' }))
    await listed()

    await fireEvent.click(remove())
    answer()

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('the server answered 500'))).toBe(true))
    expect(screen.getByText('order o-1')).toBeTruthy()
  })
})
