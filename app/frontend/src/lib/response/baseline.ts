// Which earlier send the response pane marks a new response against ("Send, then see what changed").
// The marks come from the comparison the Actions menu already offers (RequestService.CompareWith): this file only picks
// the send to compare with.
// Before: "Compare with previous" took the send right before, an error among them, so one 500 in the middle left the
// next good response with nothing sensible to be read against.

/** A send of the request as the response picker lists it (RequestView.exchanges), newest first. */
export interface ExchangeRef {
  id: number
  label: string
  /** The version of the request that was sent, when Go says. */
  version?: string
  current: boolean
}

/** The send the next response is compared with: its id for CompareWith, and when it came, "14:02:11". */
export interface Baseline {
  id: number
  at: string
  /** The version of the request that send was of. */
  version?: string
  /** The person picked it (it stays the baseline as new responses come), rather than it being the nearest good one. */
  picked?: boolean
}

/** The status code a picker label carries ("14:02:11 · 200 · 340 ms · 1.2 KB" → 200); null when it carries none (an error with no reply, a message request). */
export function labelCode(label: string): number | null {
  const m = /^\S+ · (\d{3})(?: · |$)/.exec(label)
  return m ? Number(m[1]) : null
}

/** The time a picker label starts with ("14:02:11 · 200" → "14:02:11"). */
export function labelTime(label: string): string {
  return label.split(' · ')[0]
}

/**
 * Whether a send in the picker got an answer: one that was cancelled, aborted or failed with no reply is listed with
 * its outcome in words where an answer has a code ("14:02:11 · cancelled"). A pop or a line that says "arrived" is for
 * an answer only.
 */
export function isAnswered(label: string): boolean {
  const outcome = label.split(' · ')[1]
  return !!outcome && !['cancelled', 'aborted', 'error', 'skipped'].includes(outcome)
}

/**
 * Whether a response may be what later responses are compared with: an answer below 400. An error never is, so what
 * was being tracked survives a failed send. A 200 whose checks failed is still a baseline: its body is a real answer.
 */
export function isBaselineCode(code: number | string | null | undefined): boolean {
  const n = typeof code === 'number' ? code : parseInt(String(code ?? ''), 10)
  return Number.isFinite(n) && n >= 100 && n < 400
}

/**
 * The send older than the shown one that the shown response is marked against: the one the person picked, while it is
 * still older than what is shown and listed, else the nearest earlier one that was good.
 * Before: it was always the nearest good one of the same version, so "what did version 2 change?" or "what changed since
 * this morning's response?" could not be asked.
 */
export function pickBaseline(exchanges: readonly ExchangeRef[], picked: number | null = null): Baseline | null {
  const shown = Math.max(
    exchanges.findIndex((e) => e.current),
    0,
  )
  const chosen = picked === null ? -1 : exchanges.findIndex((e) => e.id === picked)
  if (chosen > shown && isAnswered(exchanges[chosen].label)) {
    const e = exchanges[chosen]
    return { id: e.id, at: labelTime(e.label), version: e.version, picked: true }
  }
  for (const e of exchanges.slice(shown + 1)) {
    if (isBaselineCode(labelCode(e.label))) return { id: e.id, at: labelTime(e.label), version: e.version }
  }
  return null
}

/** The sends the person may pick as the baseline: the answered ones older than the shown response, newest first. */
export function baselineChoices(exchanges: readonly ExchangeRef[]): ExchangeRef[] {
  const shown = Math.max(
    exchanges.findIndex((e) => e.current),
    0,
  )
  return exchanges.slice(shown + 1).filter((e) => isAnswered(e.label))
}

/** How the header names the baseline: "14:02:11", and "14:02:11 · v2" when it was a send of another version than the shown one. */
export function baselineName(b: Baseline, shownVersion: string | undefined): string {
  return b.version && shownVersion && b.version !== shownVersion ? `${b.at} · v${b.version}` : b.at
}
