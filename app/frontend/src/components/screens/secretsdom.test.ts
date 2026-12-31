// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import type { SecretsView } from '$lib/app/types'
import { secretGrid } from '$lib/testing/secretgrid'
import SecretsScreen from './SecretsScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The Secrets screen over a fake Go. A secret is the one thing the window must not leave lying about: its box hides
// what is typed, a stored value shows only on request and only for a short time, and a refusal keeps what was typed.
// The values below are made up for the test.

const VALUE = 'pw-1234567'

const secret = (name: string, state = 'stored', environment = 'staging') => ({ environment, name, state, usedBy: [] as { kind: string; label: string; node: string }[] })
const view = (secrets = [secret('db_password'), secret('api_key', 'missing')], vault = { exists: true, unlocked: true, prompts: false, autoLockSeconds: 0, locksInSeconds: 0 }): SecretsView => ({ vault, secrets, ...secretGrid(secrets), reveals: 0 })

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
  await screen.findByRole('table')
}

const button = (name: string | RegExp) => screen.getByRole('button', { name }) as HTMLButtonElement
const cell = (name: string, env = 'staging') => screen.getByRole('button', { name: new RegExp(`^${name} in ${env}:`) })
const show = () => button(/^Show for/)

describe('the Secrets screen: listing', () => {
  it('Given declared secrets When it opens Then each is a row against its environment, with no value in the page', async () => {
    await shown()

    expect(screen.getByRole('columnheader', { name: 'staging' })).toBeTruthy()
    expect(cell('db_password').textContent).toContain('••••••')
    expect(cell('api_key').textContent).toContain('set')
    expect(screen.getByText('1 missing')).toBeTruthy()
    expect(screen.queryByDisplayValue(VALUE)).toBeNull()
  })

  it('Given an environment that does not declare a secret When it opens Then the cell says it is not needed', async () => {
    fake.answer('SecretsService.State', () => view([secret('db_password'), secret('token', 'stored', 'local')]))

    await shown()

    expect(screen.getAllByText('not needed').length).toBe(2)
  })

  it('Given no secret is declared When it opens Then it says how to declare one, not an empty grid', async () => {
    fake.answer('SecretsService.State', () => view([]))

    render(SecretsScreen)

    await screen.findByText('No secret is declared yet')
    expect(screen.queryByRole('table')).toBeNull()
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

    await screen.findByRole('table')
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

  it('Given the missing count When it is pressed Then only the rows with a gap stay', async () => {
    await shown()

    await fireEvent.click(button(/1 missing/))

    expect(screen.queryByRole('button', { name: /^db_password in/ })).toBeNull()
    expect(cell('api_key')).toBeTruthy()
  })
})

describe('the Secrets screen: storing a value', () => {
  const gap = async () => {
    await shown()
    await fireEvent.click(cell('api_key'))
    return screen.getByLabelText('Value of api_key') as HTMLInputElement
  }

  it('Given a gap is picked When nothing is typed Then Store is off; typing turns it on', async () => {
    const box = await gap()
    expect(box.type).toBe('password')
    expect(button('Store').disabled).toBe(true)

    await fireEvent.input(box, { target: { value: VALUE } })

    expect(button('Store').disabled).toBe(false)
  })

  it('Given a typed value When Store is pressed Then it goes to the vault once, the box empties and a toast confirms without the value', async () => {
    fake.answer('SecretsService.Set', () => undefined)
    const box = await gap()
    await fireEvent.input(box, { target: { value: VALUE } })

    await fireEvent.click(button('Store'))

    await waitFor(() => expect(fake.callsTo('SecretsService.Set')).toEqual([['staging', 'api_key', VALUE]]))
    await waitFor(() => expect(box.value).toBe(''))
    expect(ui.toasts.map((t) => t.text)).toContain('Stored api_key in staging')
    expect(ui.toasts.some((t) => t.text.includes(VALUE))).toBe(false)
  })

  it('Given the vault refuses the value When Store is pressed Then the reason is shown and the typed value stays', async () => {
    // Before: a refusal from the vault was dropped, and the box was cleared as if it had been stored.
    fake.answer('SecretsService.Set', () => Promise.reject(new Error('the vault is locked')))
    const box = await gap()
    await fireEvent.input(box, { target: { value: VALUE } })

    await fireEvent.click(button('Store'))

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('the vault is locked'))).toBe(true))
    expect(box.value).toBe(VALUE)
    expect(ui.toasts.some((t) => t.text.includes(VALUE))).toBe(false)
  })

  it('Given a stored value When Replace is pressed Then a new one can be typed', async () => {
    fake.answer('SecretsService.Set', () => undefined)
    await shown()
    await fireEvent.click(button('Replace'))

    await fireEvent.input(screen.getByLabelText('Value of db_password'), { target: { value: VALUE } })
    await fireEvent.click(button('Store'))

    await waitFor(() => expect(fake.callsTo('SecretsService.Set')).toEqual([['staging', 'db_password', VALUE]]))
  })

  it('Given a new secret When its name and value are stored Then it is declared in the chosen environment', async () => {
    // Before: a secret could only be declared in the environment's own editor.
    fake.answer('SecretsService.Declare', () => '')
    await shown()
    await fireEvent.click(button('New secret'))
    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'slack_hook' } })
    await fireEvent.input(screen.getByLabelText('Value'), { target: { value: VALUE } })

    await fireEvent.click(button('Store'))

    await waitFor(() => expect(fake.callsTo('SecretsService.Declare')).toEqual([['staging', 'slack_hook', VALUE]]))
  })

  it('Given a value provided by an environment variable When it is picked Then it cannot be typed over or shown', async () => {
    fake.answer('SecretsService.State', () => view([secret('db_password', 'overridden')]))

    render(SecretsScreen)

    await screen.findByRole('table')
    expect(screen.queryByLabelText('Value of db_password')).toBeNull()
    expect(screen.queryByRole('button', { name: /^Show for/ })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Remove' })).toBeNull()
    expect(screen.getByText(/environment variable provides this value/)).toBeTruthy()
  })
})

describe('the Secrets screen: showing a value', () => {
  it('Given a gap is picked Then there is nothing to Show or Remove', async () => {
    await shown()

    await fireEvent.click(cell('api_key'))

    expect(screen.queryByRole('button', { name: /^Show for/ })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Remove' })).toBeNull()
  })

  it('Given Show When it is pressed Then the value shows read-only with Hide, and the screen counts the reveal', async () => {
    fake.answer('SecretsService.Reveal', () => VALUE)
    await shown()

    await fireEvent.click(show())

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
    await fireEvent.click(show())
    await screen.findByDisplayValue(VALUE)

    vi.advanceTimersByTime(15_000)

    await waitFor(() => expect(screen.queryByDisplayValue(VALUE)).toBeNull())
  })

  it('Given a shown value When the window loses focus Then it is hidden at once', async () => {
    fake.answer('SecretsService.Reveal', () => VALUE)
    await shown()
    await fireEvent.click(show())
    await screen.findByDisplayValue(VALUE)

    await fireEvent.blur(window)

    await waitFor(() => expect(screen.queryByDisplayValue(VALUE)).toBeNull())
  })

  it('Given a shown value When the page is hidden Then it is hidden at once', async () => {
    fake.answer('SecretsService.Reveal', () => VALUE)
    await shown()
    await fireEvent.click(show())
    await screen.findByDisplayValue(VALUE)

    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'hidden' })
    document.dispatchEvent(new Event('visibilitychange'))

    await waitFor(() => expect(screen.queryByDisplayValue(VALUE)).toBeNull())
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'visible' })
  })

  it('Given the vault refuses to reveal When Show is pressed Then the reason is shown and no value appears', async () => {
    fake.answer('SecretsService.Reveal', () => Promise.reject(new Error('the vault is locked')))
    await shown()

    await fireEvent.click(show())

    await waitFor(() => expect(document.body.textContent).toContain('the vault is locked'))
    expect(screen.queryByLabelText('Stored value of db_password')).toBeNull()
  })

  it('Given the page goes away When a value is shown Then nothing keeps it', async () => {
    // The value is held in one variable of the screen; leaving the screen drops it.
    fake.answer('SecretsService.Reveal', () => VALUE)
    await shown()
    await fireEvent.click(show())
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

    await fireEvent.click(button('Remove'))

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
    await fireEvent.click(button('Remove'))

    if (ui.dialog?.kind === 'confirm') ui.dialog.done()

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('the vault is read-only'))).toBe(true))
  })
})

describe('the Secrets screen: what uses a secret', () => {
  it('Given a secret used by a request and an authentication When it opens Then both are listed and the request is a way to it', async () => {
    fake.answer('SecretsService.State', () => view([{ ...secret('db_password'), usedBy: [{ kind: 'request', label: 'orders/get', node: 'r:C1:R1' }, { kind: 'auth', label: 'Bearer login', node: '' }] }]))

    await shown()

    expect(button('orders/get')).toBeTruthy()
    expect(screen.getByTitle('An authentication').textContent).toBe('Bearer login')
  })

  it('Given a secret used in more places than fit When more is pressed Then all are listed', async () => {
    const usedBy = ['a', 'b', 'c'].map((label) => ({ kind: 'request', label, node: `r:C1:${label}` }))
    fake.answer('SecretsService.State', () => view([{ ...secret('db_password'), usedBy }]))
    await shown()
    expect(screen.queryByRole('button', { name: 'c' })).toBeNull()

    await fireEvent.click(button('+1 more'))

    expect(button('c')).toBeTruthy()
  })

  it('Given a secret nothing uses When it opens Then it says so', async () => {
    await shown()

    expect(screen.getAllByText('Not used by any file').length).toBe(2)
  })
})
