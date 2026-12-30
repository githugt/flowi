// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import type { SecretsView } from '$lib/app/types'
import SecretsScreen from './SecretsScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The Secrets screen over a fake Go. A secret is the one thing the window must not leave lying about: its box hides
// what is typed, a stored value shows only on request and only for a short time, and a refusal keeps what was typed.
// The values below are made up for the test.

const VALUE = 'pw-1234567'

const secret = (name: string, state = 'stored', environment = 'staging') => ({ environment, name, state, usedBy: [] as { kind: string; label: string; node: string }[] })
const view = (secrets = [secret('db_password'), secret('api_key', 'missing')], vault = { exists: true, unlocked: true, prompts: false, autoLockSeconds: 0, locksInSeconds: 0 }): SecretsView => ({ vault, secrets, reveals: 0 })

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts = []
  fake.answer('PassphraseService.Unlock', () => undefined)
  fake.answer('SecretsService.State', () => view())
})
afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

async function shown() {
  render(SecretsScreen)
  await screen.findByText('db_password')
}

describe('the Secrets screen: listing', () => {
  it('Given declared secrets When it opens Then each is listed by environment with its state and a hidden value box', async () => {
    await shown()

    expect(screen.getByRole('heading', { name: 'staging' })).toBeTruthy()
    expect(screen.getByText('stored')).toBeTruthy()
    expect(screen.getByText('missing')).toBeTruthy()
    const box = screen.getByLabelText('Value of db_password') as HTMLInputElement
    expect(box.type).toBe('password')
    expect(box.value).toBe('')
    expect(box.placeholder).toBe('type to replace')
  })

  it('Given no secret is declared When it opens Then it says how to declare one, not an empty list', async () => {
    fake.answer('SecretsService.State', () => view([]))

    render(SecretsScreen)

    await screen.findByText('No secret is declared yet')
    expect(screen.queryByRole('button', { name: 'Show' })).toBeNull()
  })

  it('Given the state cannot be read When it opens Then the failure is told with Try again, and it loads once Go answers', async () => {
    // Before: a failed load left an empty list, which read as "no secret is declared".
    let ok = false
    fake.answer('SecretsService.State', () => (ok ? view() : Promise.reject(new Error('the vault is damaged'))))
    render(SecretsScreen)

    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toContain('the vault is damaged')
    expect(screen.queryByText('No secret is declared yet')).toBeNull()
    ok = true
    await fireEvent.click(screen.getByRole('button', { name: 'Try again' }))

    await screen.findByText('db_password')
  })

  it('Given the vault is open When it is shown Then Lock now is on and locks it; a locked vault cannot be locked again', async () => {
    fake.answer('SecretsService.LockVault', () => undefined)
    await shown()

    await fireEvent.click(screen.getByRole('button', { name: 'Lock now' }))

    expect(fake.called('SecretsService.LockVault')).toBe(true)
    await waitFor(() => expect(ui.toasts.some((t) => t.text === 'Vault locked')).toBe(true))
    cleanup()
    fake.answer('SecretsService.State', () => view(undefined, { exists: true, unlocked: false, prompts: true, autoLockSeconds: 0, locksInSeconds: 0 }))
    render(SecretsScreen)
    await screen.findByText('Vault locked')
    expect((screen.getByRole('button', { name: 'Lock now' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('Given Only secrets with no value When it is ticked Then the stored ones are hidden, and a vault with none missing says so', async () => {
    await shown()

    await fireEvent.click(screen.getByLabelText(/Only secrets with no value/))

    expect(screen.queryByText('db_password')).toBeNull()
    expect(screen.getByText('api_key')).toBeTruthy()
    cleanup()
    fake.answer('SecretsService.State', () => view([secret('db_password')]))
    render(SecretsScreen)
    await screen.findByText('db_password')
    await fireEvent.click(screen.getByLabelText(/Only secrets with no value/))
    expect(screen.getByText('Every secret has a value.')).toBeTruthy()
  })
})

describe('the Secrets screen: storing a value', () => {
  it('Given nothing typed When the screen shows Then Store is off; typing turns it on', async () => {
    await shown()
    const store = screen.getAllByRole('button', { name: 'Store' })[0] as HTMLButtonElement
    expect(store.disabled).toBe(true)

    await fireEvent.input(screen.getByLabelText('Value of db_password'), { target: { value: VALUE } })

    expect(store.disabled).toBe(false)
  })

  it('Given a typed value When Store is pressed Then it goes to the vault once, the box empties and a toast confirms without the value', async () => {
    fake.answer('SecretsService.Set', () => undefined)
    await shown()
    const box = screen.getByLabelText('Value of db_password') as HTMLInputElement
    await fireEvent.input(box, { target: { value: VALUE } })

    await fireEvent.click(screen.getAllByRole('button', { name: 'Store' })[0])

    await waitFor(() => expect(fake.callsTo('SecretsService.Set')).toEqual([['staging', 'db_password', VALUE]]))
    await waitFor(() => expect(box.value).toBe(''))
    expect(ui.toasts.map((t) => t.text)).toContain('Stored db_password in staging')
    expect(ui.toasts.some((t) => t.text.includes(VALUE))).toBe(false)
  })

  it('Given the vault refuses the value When Store is pressed Then the reason is shown and the typed value stays', async () => {
    // Before: a refusal from the vault was dropped, and the box was cleared as if it had been stored.
    fake.answer('SecretsService.Set', () => Promise.reject(new Error('the vault is locked')))
    await shown()
    const box = screen.getByLabelText('Value of db_password') as HTMLInputElement
    await fireEvent.input(box, { target: { value: VALUE } })

    await fireEvent.click(screen.getAllByRole('button', { name: 'Store' })[0])

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('the vault is locked'))).toBe(true))
    expect(box.value).toBe(VALUE)
    expect(ui.toasts.some((t) => t.text.includes(VALUE))).toBe(false)
  })

  it('Given a value provided by an environment variable When the row shows Then it cannot be typed over or shown', async () => {
    fake.answer('SecretsService.State', () => view([secret('db_password', 'overridden')]))

    render(SecretsScreen)

    await screen.findByText('db_password')
    expect((screen.getByLabelText('Value of db_password') as HTMLInputElement).disabled).toBe(true)
    expect((screen.getByRole('button', { name: 'Show' }) as HTMLButtonElement).disabled).toBe(true)
    expect((screen.getByRole('button', { name: 'Remove' }) as HTMLButtonElement).disabled).toBe(true)
  })
})

describe('the Secrets screen: showing a value', () => {
  it('Given a missing secret When the row shows Then there is nothing to Show or Remove', async () => {
    await shown()

    const rows = screen.getAllByRole('button', { name: 'Show' }) as HTMLButtonElement[]

    // db_password (stored) first, api_key (missing) second
    expect(rows.map((b) => b.disabled)).toEqual([false, true])
  })

  it('Given Show When it is pressed Then the value shows read-only with Hide, and the screen counts the reveal', async () => {
    fake.answer('SecretsService.Reveal', () => VALUE)
    await shown()

    await fireEvent.click(screen.getAllByRole('button', { name: 'Show' })[0])

    const stored = (await screen.findByLabelText('Stored value of db_password')) as HTMLInputElement
    expect(stored.value).toBe(VALUE)
    expect(stored.readOnly).toBe(true)
    expect(fake.callsTo('SecretsService.Reveal')).toEqual([['staging', 'db_password']])
    expect(screen.getByText('Revealed 1 time this session.')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Hide' })).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Hide' }))
    expect(screen.queryByDisplayValue(VALUE)).toBeNull()
  })

  it('Given a shown value When 15 seconds pass Then it is hidden again', async () => {
    fake.answer('SecretsService.Reveal', () => VALUE)
    vi.useFakeTimers({ shouldAdvanceTime: true })
    await shown()
    await fireEvent.click(screen.getAllByRole('button', { name: 'Show' })[0])
    await screen.findByDisplayValue(VALUE)

    vi.advanceTimersByTime(15_000)

    await waitFor(() => expect(screen.queryByDisplayValue(VALUE)).toBeNull())
  })

  it('Given a shown value When the window loses focus Then it is hidden at once', async () => {
    fake.answer('SecretsService.Reveal', () => VALUE)
    await shown()
    await fireEvent.click(screen.getAllByRole('button', { name: 'Show' })[0])
    await screen.findByDisplayValue(VALUE)

    await fireEvent.blur(window)

    await waitFor(() => expect(screen.queryByDisplayValue(VALUE)).toBeNull())
  })

  it('Given a shown value When the page is hidden Then it is hidden at once', async () => {
    fake.answer('SecretsService.Reveal', () => VALUE)
    await shown()
    await fireEvent.click(screen.getAllByRole('button', { name: 'Show' })[0])
    await screen.findByDisplayValue(VALUE)

    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'hidden' })
    document.dispatchEvent(new Event('visibilitychange'))

    await waitFor(() => expect(screen.queryByDisplayValue(VALUE)).toBeNull())
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'visible' })
  })

  it('Given the vault refuses to reveal When Show is pressed Then the reason is shown and no value appears', async () => {
    fake.answer('SecretsService.Reveal', () => Promise.reject(new Error('the vault is locked')))
    await shown()

    await fireEvent.click(screen.getAllByRole('button', { name: 'Show' })[0])

    await waitFor(() => expect(document.body.textContent).toContain('the vault is locked'))
    expect(screen.queryByLabelText('Stored value of db_password')).toBeNull()
  })

  it('Given the page goes away When a value is shown Then nothing keeps it', async () => {
    // The value is held in one variable of the screen; leaving the screen drops it.
    fake.answer('SecretsService.Reveal', () => VALUE)
    await shown()
    await fireEvent.click(screen.getAllByRole('button', { name: 'Show' })[0])
    await screen.findByDisplayValue(VALUE)

    cleanup()

    expect(document.body.textContent).not.toContain(VALUE)
    expect(document.body.innerHTML).not.toContain(VALUE)
  })
})

describe('the Secrets screen: removing a value', () => {
  it('Given Remove When it is pressed Then it asks first, saying it cannot be undone, and removes only after the answer', async () => {
    fake.answer('SecretsService.Unset', () => undefined)
    await shown()

    await fireEvent.click(screen.getAllByRole('button', { name: 'Remove' }).find((b) => !(b as HTMLButtonElement).disabled)!)

    expect(fake.callsTo('SecretsService.Unset')).toHaveLength(0)
    expect(ui.dialog?.kind).toBe('confirm')
    if (ui.dialog?.kind === 'confirm') {
      expect(ui.dialog.text).toContain('cannot be recovered')
      expect(ui.dialog.text).toContain('db_password')
      ui.dialog.done()
    }
    await waitFor(() => expect(fake.callsTo('SecretsService.Unset')).toEqual([['staging', 'db_password']]))
  })

  it('Given the vault refuses the removal When it is confirmed Then an error toast says why', async () => {
    fake.answer('SecretsService.Unset', () => Promise.reject(new Error('the vault is read-only')))
    await shown()
    await fireEvent.click(screen.getAllByRole('button', { name: 'Remove' }).find((b) => !(b as HTMLButtonElement).disabled)!)

    if (ui.dialog?.kind === 'confirm') ui.dialog.done()

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('the vault is read-only'))).toBe(true))
  })
})

describe('the Secrets screen: what uses a secret', () => {
  it('Given a secret used by a request and an authentication When its line is pressed Then both are listed and the request opens', async () => {
    fake.answer('SecretsService.State', () => view([{ ...secret('db_password'), usedBy: [{ kind: 'request', label: 'orders/get', node: 'r:C1:R1' }, { kind: 'auth', label: 'Bearer login', node: '' }] }]))
    render(SecretsScreen)

    await fireEvent.click(await screen.findByRole('button', { name: 'Used by 2: 1 request, 1 authentication' }))

    expect(screen.getByRole('button', { name: 'orders/get' })).toBeTruthy()
    expect(screen.getByText('Bearer login (authentication)')).toBeTruthy()
  })

  it('Given a secret nothing uses When the row shows Then it says so', async () => {
    await shown()

    expect(screen.getAllByText('Not used by any file').length).toBe(2)
  })
})
