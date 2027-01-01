// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { askSecret, secretAsk } from '$lib/secrets/ask.svelte'
import { fake } from '$lib/testing/fakewails'
import SecretPicker from './SecretPicker.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The values below are made up for the test.
const VALUE = 'pw-1234567'
const places = [
  { environment: 'staging', colour: '', state: 'absent' },
  { environment: 'prod', colour: '', state: 'stored' },
]

beforeEach(() => {
  fake.reset()
  app.tree = { environments: ['staging', 'prod'], selected: 'staging', roots: [] } as never
  fake.answer('SecretsService.Places', () => places)
  fake.answer('PassphraseService.Unlock', () => undefined)
})
afterEach(() => {
  secretAsk.current?.done(null)
  cleanup()
  app.tree = null
})

const button = (name: string | RegExp) => screen.getByRole('button', { name }) as HTMLButtonElement
const open = (ask: Parameters<typeof askSecret>[0]) => {
  render(SecretPicker)
  return askSecret(ask)
}

describe('the secret picker dialog', () => {
  // Before: a typed credential was saved as typed, or stored for one environment without saying which.
  it('stores a typed value for the environment in use only, unless another is picked', async () => {
    fake.answer('SecretsService.Keep', () => '')
    const choice = open({ name: 'api_token', value: VALUE, prefix: 'Bearer ', plainIn: "the request's file" })
    await waitFor(() => expect(screen.getByText('has a value')).toBeTruthy())

    await fireEvent.click(button('Save as secret'))

    expect(await choice).toMatchObject({ kind: 'secret', reference: 'Bearer {{secret.api_token}}', stored: ['staging'] })
    expect(fake.callsTo('SecretsService.Keep')).toEqual([['api_token', [{ environment: 'staging', value: VALUE }]]])
  })

  it('warns what plain text means, and stores nothing when it is chosen', async () => {
    const choice = open({ name: 'api_token', value: VALUE, plainIn: "the request's file" })

    await fireEvent.click(await screen.findByText('Plain text'))
    expect(screen.getByRole('alert').textContent).toContain("Saved in the request's file exactly as typed.")
    await fireEvent.click(button('Save as plain text'))

    expect(await choice).toEqual({ kind: 'plain', value: VALUE })
    expect(fake.callsTo('SecretsService.Keep')).toHaveLength(0)
  })

  it('stays open with the reason when the vault refuses, without the value in it', async () => {
    fake.answer('SecretsService.Keep', () => 'Not stored in staging: the vault is locked.')
    void open({ name: 'api_token', value: VALUE })
    await waitFor(() => expect(screen.getByText('has a value')).toBeTruthy())

    await fireEvent.click(button('Save as secret'))

    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toContain('the vault is locked')
    expect(alert.textContent).not.toContain(VALUE)
    expect(secretAsk.current).toBeTruthy()
  })

  it('needs a value somewhere when there is no field to write the name into', async () => {
    void open({ name: 'api_token', fixedName: true, forEnv: 'prod', needsValue: true })
    await waitFor(() => expect(screen.getByText('has a value')).toBeTruthy())

    expect(button('Save as secret').disabled).toBe(true)
    expect(screen.getByRole('status').textContent).toBe('Type the value.')
  })

  it('hands the value of the form’s own environment back instead of storing it', async () => {
    fake.answer('SecretsService.Places', () => [{ environment: 'staging', colour: '', state: 'plain' }])
    const choice = open({ name: 'token', fixedName: true, value: VALUE, ownEnv: 'staging' })
    await waitFor(() => expect(screen.getByText(/saved with the form/)).toBeTruthy())

    await fireEvent.click(button('Save as secret'))

    expect(await choice).toMatchObject({ kind: 'secret', own: VALUE })
    expect(fake.callsTo('SecretsService.Keep')).toHaveLength(0)
  })
})
