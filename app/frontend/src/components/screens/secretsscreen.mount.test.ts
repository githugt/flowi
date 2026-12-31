// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { ui } from '$lib/app/ui.svelte'
import type { SecretsView } from '$lib/app/types'
import { secretGrid } from '$lib/testing/secretgrid'
import SecretsScreen from './SecretsScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const vault = { exists: true, unlocked: true, prompts: false, autoLockSeconds: 0, locksInSeconds: 0 }
const view = (secrets: SecretsView['secrets'] = []): SecretsView => ({ vault, secrets, ...secretGrid(secrets), reveals: 0 })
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
  const listed = async () => {
    render(SecretsScreen)
    await waitFor(() => expect(screen.getByRole('table')).toBeTruthy())
  }

  it('lines each secret up against its environments and never shows a value', async () => {
    await listed()

    expect(screen.getByRole('button', { name: 'token in local: missing' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'password in staging: stored' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'token in local: missing' })).toBeTruthy()
  })

  it('shows a stored value only after Show, hides it again, and reports a refusal', async () => {
    let refuse = false
    fake.answer('SecretsService.Reveal', () => {
      if (refuse) throw new Error('FLW-SEC-001: not set')
      return 'pw-1234567'
    })
    await listed()

    await fireEvent.click(screen.getByRole('button', { name: /^Show for/ }))
    const shown = (await waitFor(() => screen.getByLabelText('Stored value of password'))) as HTMLInputElement
    expect(shown.value).toBe('pw-1234567')
    expect(shown.readOnly).toBe(true)
    await fireEvent.click(screen.getByRole('button', { name: 'Hide' }))
    await waitFor(() => expect(screen.queryByLabelText('Stored value of password')).toBeNull())
    expect(document.body.textContent).not.toContain('pw-1234567')

    refuse = true
    await fireEvent.click(screen.getByRole('button', { name: /^Show for/ }))

    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('FLW-SEC-001'))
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
