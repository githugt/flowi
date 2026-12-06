// What a request's checks, extractions and outcome rules do with the response on screen (Go's TryResult, nothing sent),
// asked once per request and shared: the result lane under the response, the Extract and Outcomes sections of the
// editor and the marks in the response tree all read the same answer, so a rule being written shows its result
// wherever it is looked at.
// Before: only the lane asked, so the Extract and Outcomes tabs, where the rules are written, could not say what a rule did.
import { untrack } from 'svelte'
import { RequestService } from '../../bindings/github.com/githugt/flowi/app/internal/bridge'
import type { ResultTry } from './resultlane'
import type { RequestView } from './types'

/** How long a request waits after its last change before asking: typing in a rule is one question, not one per key. */
export const ASK_AFTER_MS = 150

const store = $state<Record<string, ResultTry | null>>({})
/** The key last asked for, by request: what asking again for the same state skips. */
const asked = new Map<string, string>()
const timers = new Map<string, ReturnType<typeof setTimeout>>()

/** What the rules did with the response of a request on screen; null before it is known or when there is no response to try. */
export function resultTry(node: string): ResultTry | null {
  return store[node] ?? null
}

/** The state a try depends on: the response shown (by its time and send) and the rules it tries. */
export function tryKey(view: RequestView): string {
  const v = view.current
  return JSON.stringify([view.node, view.response?.at, view.exchanges?.find((e) => e.current)?.id, v.Assert, v.Extract, v.Outcomes])
}

async function ask(node: string, key: string) {
  try {
    const t = (await RequestService.TryResult(node)) as unknown as ResultTry
    if (asked.get(node) === key) store[node] = t.at ? t : null
  } catch {
    if (asked.get(node) === key) store[node] = null
  }
}

/** Asks (after a pause) unless this state was asked already; a newer state replaces one still on its way. */
export function requestTry(node: string, key: string) {
  if (asked.get(node) === key) return
  asked.set(node, key)
  clearTimeout(timers.get(node))
  timers.set(node, setTimeout(() => void ask(node, key), ASK_AFTER_MS))
}

/** Asks again now for the state last asked: after something outside the request changed (an arrow added to a flow). */
export function refreshResultTry(node: string) {
  const key = asked.get(node)
  if (key !== undefined) void ask(node, key)
}

/** Forgets what is known of a request, when its tab is closed. */
export function forgetResultTry(node: string) {
  clearTimeout(timers.get(node))
  timers.delete(node)
  asked.delete(node)
  delete store[node]
}

/** Keeps the try of a request current while the calling component lives: call it once while the component starts. */
export function trackResultTry(view: () => RequestView) {
  $effect(() => {
    const v = view()
    const key = tryKey(v)
    requestTry(untrack(() => v.node), key)
  })
}
