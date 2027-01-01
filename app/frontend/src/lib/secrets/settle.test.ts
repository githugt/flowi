import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { secretAsk } from './ask.svelte'
import { settleRequestSecrets } from './settle'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const token = { id: 'header:Authorization', field: 'Authorization', use: 'Header Authorization', prefix: 'Bearer ', literal: 'fake-token', suggested: 'orders_authorization' }
const asked = () => vi.waitFor(() => expect(secretAsk.current).toBeTruthy())

describe('settling a request’s credentials', () => {
  beforeEach(() => {
    fake.reset()
    fake.answer('RequestService.PlainSecrets', () => [token])
  })

  it('writes the secret’s name where the value was, without the value', async () => {
    const done = settleRequestSecrets('r:1')
    await asked()
    secretAsk.current!.done({ kind: 'secret', name: 'orders_authorization', reference: 'Bearer {{secret.orders_authorization}}' })

    expect(await done).toBe(true)
    expect(fake.callsTo('RequestService.ReplaceCredential')).toEqual([['r:1', 'header:Authorization', '{{secret.orders_authorization}}']])
  })

  it('stops the save when the question is closed, and changes nothing when plain text is kept', async () => {
    const closed = settleRequestSecrets('r:1')
    await asked()
    secretAsk.current!.done(null)
    expect(await closed).toBe(false)

    const plain = settleRequestSecrets('r:1')
    await asked()
    secretAsk.current!.done({ kind: 'plain', value: 'fake-token' })
    expect(await plain).toBe(true)
    expect(fake.callsTo('RequestService.ReplaceCredential')).toHaveLength(0)
  })
})
