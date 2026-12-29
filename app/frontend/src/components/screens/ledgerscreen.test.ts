// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import type { LedgerView } from '$lib/app/types'
import LedgerScreen from './LedgerScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const entry = (label: string, state = 'pending', removable = true, detail = '') => ({ label, request: 'orders/delete', with: `id=${label}`, state, detail, removable })
const run = (entries = [entry('order o-1')]) => ({ run: 'r1', flow: 'F1', flowName: 'Checkout', env: 'staging', at: '2026-12-28 10:00', entries, removable: entries.some((e) => e.removable) })
const view = (runs = [run()]): LedgerView => ({ scopes: [{ scope: 'C1', label: 'Demo shop', runs, error: '' }] })

beforeEach(() => {
  fake.reset()
  fake.answer('LedgerService.State', () => view())
})
afterEach(cleanup)

describe('the Ledger screen', () => {
  it('lists each run with what it left, the request that removes it and why it is there', async () => {
    fake.answer('LedgerService.State', () => view([run([entry('order o-1', 'failed', true, 'the server answered 500'), entry('order o-2')])]))

    render(LedgerScreen)

    await waitFor(() => expect(screen.getByText('Checkout')).toBeTruthy())
    expect(screen.getByText('2 things left')).toBeTruthy()
    expect(screen.getByText('removal failed')).toBeTruthy()
    expect(screen.getByText('the server answered 500')).toBeTruthy()
    expect(screen.getAllByText(/orders\/delete \(id=order o-/).length).toBe(2)
  })

  it('says nothing was left behind when the ledger is empty', async () => {
    fake.answer('LedgerService.State', () => view([]))

    render(LedgerScreen)

    await waitFor(() => expect(screen.getByText('Nothing left behind')).toBeTruthy())
  })

  it('does not offer to remove a run whose only entry holds a secret', async () => {
    // Before: n/a. A saved run masks the secret, so sending it would send the mask.
    fake.answer('LedgerService.State', () => view([run([entry('order o-1', 'pending', false)])]))

    render(LedgerScreen)

    await waitFor(() => expect(screen.getByText('Checkout')).toBeTruthy())
    expect((screen.getByRole('button', { name: 'Remove…' }) as HTMLButtonElement).disabled).toBe(true)
    expect(screen.getByText('holds a secret')).toBeTruthy()
  })

  it('shows an error Go gave for a collection whose runs could not be read', async () => {
    fake.answer('LedgerService.State', () => ({ scopes: [{ scope: 'C1', label: 'Demo shop', runs: [], error: 'reading the saved runs: permission denied' }] }))

    render(LedgerScreen)

    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('permission denied'))
  })

  it('asks before it changes data on a server, then removes the run and reads the ledger again', async () => {
    fake.answer('LedgerService.Clean', () => ({ removed: 1, failed: 0, skipped: 0, problems: [], error: '' }))
    render(LedgerScreen)
    await waitFor(() => expect(screen.getByText('Checkout')).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: 'Remove…' }))

    // Before: n/a. Removal changes data on the server, so nothing is sent until the dialog is answered.
    expect(fake.callsTo('LedgerService.Clean')).toHaveLength(0)
    expect(ui.dialog?.kind).toBe('confirm')
    if (ui.dialog?.kind === 'confirm') ui.dialog.done()
    await waitFor(() => expect(fake.callsTo('LedgerService.Clean')).toHaveLength(1))
    expect(fake.callsTo('LedgerService.Clean')[0]).toEqual(['C1', 'F1', 'r1'])
    await waitFor(() => expect(fake.callsTo('LedgerService.State').length).toBeGreaterThan(1))
  })

  it('shows a removal that failed as an error and keeps the run listed', async () => {
    fake.answer('LedgerService.Clean', () => ({ removed: 0, failed: 1, skipped: 0, problems: ['order o-1: the server answered 500'], error: '' }))
    render(LedgerScreen)
    await waitFor(() => expect(screen.getByText('Checkout')).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: 'Remove…' }))
    if (ui.dialog?.kind === 'confirm') ui.dialog.done()

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('the server answered 500'))).toBe(true))
    expect(screen.getByText('Checkout')).toBeTruthy()
  })
})
