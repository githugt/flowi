// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { ui } from '$lib/app/ui.svelte'
import type { SecretsView } from '$lib/app/types'
import SecretsScreen from './SecretsScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const vault = { exists: true, unlocked: true, prompts: false, autoLockSeconds: 0, locksInSeconds: 0 }
const view = (secrets: SecretsView['secrets'] = []): SecretsView => ({ vault, secrets, reveals: 0 })
const stored = { environment: 'staging', name: 'password', state: 'stored', usedBy: [] }
const missing = { environment: 'local', name: 'token', state: 'missing', usedBy: [] }

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts.length = 0
  fake.answer('SecretsService.State', () => view([stored, missing]))
})
afterEach(cleanup)

describe('the Secrets screen, mounted', () => {
  it('lists each secret by environment with its state and never a value', async () => {
    render(SecretsScreen)

    await waitFor(() => expect(screen.getByText('password')).toBeTruthy())
    expect(screen.getByText('token')).toBeTruthy()
    expect(screen.getByText('stored')).toBeTruthy()
    expect(screen.getByText('missing')).toBeTruthy()
    // A stored secret's box is empty and hidden: the value is not in the page until Show is pressed.
    const box = screen.getByLabelText('Value of password') as HTMLInputElement
    expect(box.type).toBe('password')
    expect(box.value).toBe('')
  })

  it('stores a typed value, and the box is emptied once the vault took it', async () => {
    render(SecretsScreen)
    await waitFor(() => expect(screen.getByText('token')).toBeTruthy())
    const box = screen.getByLabelText('Value of token') as HTMLInputElement

    await fireEvent.input(box, { target: { value: 'pw-1234567' } })
    await fireEvent.click(screen.getAllByRole('button', { name: 'Store' })[1])

    await waitFor(() => expect(fake.callsTo('SecretsService.Set')).toEqual([['local', 'token', 'pw-1234567']]))
    await waitFor(() => expect(box.value).toBe(''))
    expect(ui.toasts.some((t) => t.text === 'Stored token in local')).toBe(true)
  })

  it('keeps what was typed and says why when the vault refuses the value', async () => {
    // Before: a refusal was dropped and the typed value was cleared with it.
    fake.answer('SecretsService.Set', () => {
      throw new Error('FLW-SEC-002: the vault is locked and no passphrase was given')
    })
    render(SecretsScreen)
    await waitFor(() => expect(screen.getByText('token')).toBeTruthy())
    const box = screen.getByLabelText('Value of token') as HTMLInputElement

    await fireEvent.input(box, { target: { value: 'pw-1234567' } })
    await fireEvent.click(screen.getAllByRole('button', { name: 'Store' })[1])

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('FLW-SEC-002'))).toBe(true))
    expect(box.value).toBe('pw-1234567')
  })

  it('does not offer to store an empty value, or to show or remove a secret that has none', async () => {
    render(SecretsScreen)
    await waitFor(() => expect(screen.getByText('token')).toBeTruthy())

    const stores = screen.getAllByRole('button', { name: 'Store' }) as HTMLButtonElement[]
    const shows = screen.getAllByRole('button', { name: 'Show' }) as HTMLButtonElement[]
    const removes = screen.getAllByRole('button', { name: 'Remove' }) as HTMLButtonElement[]

    expect(stores.every((b) => b.disabled)).toBe(true)
    // staging/password is stored (first), local/token is missing: only the stored one can be shown or removed.
    const byName = (list: HTMLButtonElement[]) => list.map((b) => b.disabled)
    expect(byName(shows).sort()).toEqual([false, true])
    expect(byName(removes).sort()).toEqual([false, true])
  })

  it('shows a stored value only after Show, hides it again, and reports a refusal', async () => {
    fake.answer('SecretsService.Reveal', (env: string, name: string) => {
      if (name === 'password') return 'pw-1234567'
      throw new Error('FLW-SEC-001: not set')
    })
    render(SecretsScreen)
    await waitFor(() => expect(screen.getByText('password')).toBeTruthy())

    await fireEvent.click(screen.getAllByRole('button', { name: 'Show' }).find((b) => !(b as HTMLButtonElement).disabled)!)

    const shown = (await waitFor(() => screen.getByLabelText('Stored value of password'))) as HTMLInputElement
    expect(shown.value).toBe('pw-1234567')
    expect(shown.readOnly).toBe(true)
    await fireEvent.click(screen.getByRole('button', { name: 'Hide' }))
    await waitFor(() => expect(screen.queryByLabelText('Stored value of password')).toBeNull())
    expect(document.body.textContent).not.toContain('pw-1234567')
  })

  it('shows the empty state when no secret is declared, and Try again when the list cannot be read', async () => {
    fake.answer('SecretsService.State', () => view([]))
    render(SecretsScreen)
    await waitFor(() => expect(screen.getByText('No secret is declared yet')).toBeTruthy())
    cleanup()

    fake.answer('SecretsService.State', () => {
      throw new Error('the vault could not be opened')
    })
    render(SecretsScreen)

    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('the vault could not be opened'))
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy()
  })
})
