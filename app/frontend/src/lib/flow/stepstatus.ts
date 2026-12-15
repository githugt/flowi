// What a step's status word means, for the few places that hold only the word. Go decides (internal/vm
// IsFailedStatus) and sends `failed` with every run, step and history row; the views read that flag. What is left here
// is the canvas arrows (lib/canvas/edgetaken, which work from a status worked out per card) and the wash of a changed status
// (lib/ui/motion), which have no view to carry the flag, and the retry choice (lib/flow/retry), which keeps its own rule.

const FAILED = new Set(['failed', 'error', 'aborted'])
const RETRYABLE = new Set(['failed', 'error'])

/** A step that did not finish well: it failed, hit an error, or was aborted. */
export function isFailedStatus(status: string | undefined): boolean {
  return FAILED.has(status ?? '')
}

/**
 * A step worth running again from here. "aborted" is left out on purpose: a step is aborted because something before
 * it stopped the run (or the person stopped it), so the cause is the earlier failed step, which is the one to retry.
 */
export function isRetryableStatus(status: string | undefined): boolean {
  return RETRYABLE.has(status ?? '')
}
