// The events Go sends to the window, named once.
// Before: each Events.On('…') spelled the name as a bare string, so a renamed or mistyped event listened to nothing and
// nothing said so. A test compares this list with the names Go emits.
import { Events } from '@wailsio/runtime'

export const eventNames = [
  'approvals', 'authprompt', 'auths', 'blueprints', 'capture', 'chaintry', 'clipboard', 'close', 'connections', 'deleted', 'destinations', 'environment', 'flow', 'flowhistory', 'flowrun', 'fuzzrun', 'hooks',
  'import', 'live', 'load', 'manager', 'matrix', 'menu', 'notebooks', 'notice', 'open', 'panels', 'panelslog', 'passphrase', 'quit-requested', 'reorder-needs-confirm',
  'recorder', 'replayer', 'request', 'runner', 'schedules', 'secrets', 'settings', 'sidebar', 'spec-origin', 'telemetry', 'tracing', 'trash', 'webhooks', 'welcome', 'workspace',
] as const

export type EventName = (typeof eventNames)[number]

/** Listens to one of Go's events; returns the function that stops listening. */
export function onEvent(name: EventName, handler: (data: any) => void): () => void {
  return Events.On(name, (e: any) => handler(e?.data))
}
