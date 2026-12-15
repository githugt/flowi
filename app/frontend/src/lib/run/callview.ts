// What the response panel is given for a request a run sent. The panel draws "a request and its response"; a call of a run
// is only the response (Go made it the way it makes a send's), so the rest of what a request carries is left empty here and
// the panel is told it is read-only (nothing in it acts on a request).
import type { RequestView, ResponseView } from '$lib/app/types'

/** The node the panel keeps its tab, body format and search under: one for the Run window, so they stay when another call is opened. */
export const CALL_NODE = 'run:call'

export function callView(name: string, response: ResponseView): RequestView {
  return {
    node: CALL_NODE,
    name,
    kind: 'http',
    selected: '',
    pipeline: [],
    hooks: { count: 0, passed: 0, failed: 0, waiting: 0, tone: '', builtInAt: -1 },
    showsMessages: response.messages.length > 0,
    exchanges: [],
    live: [],
    response,
    sending: false,
    showingHistory: false,
  } as unknown as RequestView
}
