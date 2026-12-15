// Which message requests can keep a connection open from their screen, and how the panel words its state.
// Before: a WebSocket or SSE request could only send once and wait for a count of messages.
import type { LiveView } from '$lib/app/types'

/** The protocols that can be kept open: a socket, an event stream, a broker session. A queue service cannot. */
const KEEP_OPEN = new Set(['ws', 'sse', 'mqtt', 'nats'])

/** Whether the request of this protocol offers Connect. */
export function canKeepOpen(protocol: string): boolean {
  return KEEP_OPEN.has(protocol)
}

/** What the state line of the panel says. */
export function liveStatus(live: Pick<LiveView, 'state' | 'error' | 'target'>): string {
  switch (live.state) {
    case 'connecting':
      return 'Connecting…'
    case 'open':
      return live.target ? `Connected to ${live.target}` : 'Connected'
    case 'ended':
      return live.error ? `Connection ended: ${live.error}` : 'Connection ended'
    default:
      return 'Not connected'
  }
}

/** Whether the panel stays in place of the response: while a connection is made, open or ended with something to read. */
export function liveHolds(live: Pick<LiveView, 'state' | 'messages'> | undefined): boolean {
  return !!live && (live.state === 'connecting' || live.state === 'open' || live.state === 'ended' || live.messages.length > 0)
}
