import { describe, expect, it } from 'vitest'
import { CALL_NODE, callView } from './callview'
import type { ResponseView } from '$lib/app/types'

const response = (more: Record<string, unknown> = {}) => ({ code: '200', passed: true, messages: [], received: [], sent: [], ...more }) as unknown as ResponseView

describe('callView', () => {
  it('Given a response Then the panel gets it with nothing else a request carries: no hooks, no earlier sends, nothing in flight', () => {
    const v = callView('Login', response())

    expect(v.node).toBe(CALL_NODE)
    expect(v.name).toBe('Login')
    expect(v.response?.code).toBe('200')
    expect(v.pipeline).toEqual([])
    expect(v.exchanges).toEqual([])
    expect(v.sending).toBe(false)
    expect(v.kind).toBe('http')
  })

  it('Given a call that came with messages Then the Messages tab is offered', () => {
    expect(callView('Feed', response({ messages: [{}] })).showsMessages).toBe(true)
    expect(callView('Feed', response()).showsMessages).toBe(false)
  })
})
