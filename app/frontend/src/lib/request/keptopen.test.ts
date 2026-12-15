import { describe, expect, it } from 'vitest'
import { canKeepOpen, liveHolds, liveStatus } from './keptopen'

describe('kept-open connections', () => {
  // Before: a WebSocket or SSE request could only send once and wait for a count of messages.
  it('Given a protocol Then only a socket, a stream or a broker session offers Connect', () => {
    expect(['ws', 'sse', 'mqtt', 'nats'].every(canKeepOpen)).toBe(true)
    expect(['sqs', 'kafka', 'amqp', 'sns'].some(canKeepOpen)).toBe(false)
  })

  it('Given each state Then the line says where the connection stands, with the reason when it ended', () => {
    expect(liveStatus({ state: 'idle', error: '', target: '' })).toBe('Not connected')
    expect(liveStatus({ state: 'connecting', error: '', target: '' })).toBe('Connecting…')
    expect(liveStatus({ state: 'open', error: '', target: 'wss://h/live' })).toBe('Connected to wss://h/live')
    expect(liveStatus({ state: 'ended', error: 'the server went away', target: '' })).toBe('Connection ended: the server went away')
  })

  it('Given a connection or messages to read Then the panel holds the place of the response, and an idle empty one does not', () => {
    expect(liveHolds(undefined)).toBe(false)
    expect(liveHolds({ state: 'idle', messages: [] })).toBe(false)
    expect(liveHolds({ state: 'connecting', messages: [] })).toBe(true)
    expect(liveHolds({ state: 'idle', messages: [{} as never] })).toBe(true)
  })
})

import editor from '../../components/request/RequestEditor.svelte?raw'
import panel from '../../components/response/LivePanel.svelte?raw'
import { eventNames } from '$lib/app/events'

describe('the kept-open panel wiring', () => {
  it('Given the editor Then Connect is in the send menu for the protocols that can stay open, and the panel replaces the response', () => {
    expect(editor).toContain('canKeepOpen(view.async.block.Protocol)')
    expect(editor).toContain('Connect and keep open')
    expect(editor).toContain('{#if liveShown}')
    expect(eventNames).toContain('live')
  })

  it('Given the panel Then it sends over the connection with Ctrl+Enter, disconnects and clears through the bridge', () => {
    for (const call of ['RequestService.LiveSend(node, draft)', 'RequestService.LiveDisconnect(node)', 'RequestService.LiveConnect(node)', 'RequestService.LiveClear(node)']) expect(panel).toContain(call)
    expect(panel).toContain("e.key === 'Enter'")
  })
})
