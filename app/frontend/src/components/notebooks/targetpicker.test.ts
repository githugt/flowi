// SPDX-License-Identifier: AGPL-3.0-or-later
// @vitest-environment happy-dom

import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import TargetPicker from './TargetPicker.svelte'
import type { NotebookTarget } from '$lib/app/types'

const target = (over: Partial<NotebookTarget>): NotebookTarget => ({ kind: 'request', path: 'a/b', node: 'r:C1:R', label: 'B', method: 'GET', gives: [], description: '', ...over }) as NotebookTarget

describe('the list of what a block can run', () => {
  afterEach(cleanup)

  it('writes the verb of every kind of request, FLOW for a flow, and REQ only for a request with no verb', () => {
    // Before: a GraphQL, gRPC, message or database request showed a grey REQ, as only an HTTP method was written there.
    const targets = [
      target({ path: 'auth/login', label: 'Login', method: 'POST' }),
      target({ path: 'graphql/echo', label: 'GraphQL echo', method: 'GQL' }),
      target({ path: 'users/get', label: 'Get user', method: 'GRPC' }),
      target({ path: 'live/echo', label: 'Echo socket', method: 'WS' }),
      target({ path: 'events/orders', label: 'Orders feed', method: 'SSE' }),
      target({ path: 'bus/ping', label: 'Ping', method: 'MQTT' }),
      target({ path: 'db/users', label: 'Users', method: 'POSTGRES' }),
      target({ kind: 'flow', path: 'checkout', label: 'Checkout', method: '', node: 'f:C1:F' }),
      target({ path: 'old/thing', label: 'Old', method: '' }),
    ]

    render(TargetPicker, { targets, onpick: () => {} })

    for (const verb of ['POST', 'GQL', 'GRPC', 'WS', 'SSE', 'MQTT', 'POSTGRES', 'FLOW']) expect(screen.getByText(verb)).toBeTruthy()
    expect(screen.getAllByText('REQ')).toHaveLength(1)
  })

  it('finds a request by its verb, so "grpc" lists the gRPC requests', async () => {
    const targets = [target({ path: 'auth/login', label: 'Login', method: 'POST' }), target({ path: 'users/get', label: 'Get user', method: 'GRPC' })]
    const pick = vi.fn()
    render(TargetPicker, { targets, onpick: pick })

    await fireEvent.input(screen.getByRole('searchbox'), { target: { value: 'grpc' } })
    await fireEvent.click(screen.getByRole('button', { name: /Get user/ }))

    expect(screen.queryByText('Login')).toBeNull()
    expect(pick).toHaveBeenCalledWith(expect.objectContaining({ path: 'users/get' }))
  })
})
