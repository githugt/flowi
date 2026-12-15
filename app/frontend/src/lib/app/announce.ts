// What a screen reader hears when a send finishes. The response pane draws the result silently, so someone who
// cannot see it would not know the send ended, or how.
// Before: nothing announced a finished send; only toasts were in a live region.
import { SEND_FAILED } from '$lib/response/whyfailed'

export function sendAnnouncement(sending: boolean, response: { title: string; took: string; passed: boolean } | null | undefined, error: string): string {
  if (sending) return 'Sending'
  if (error && !response) return `${SEND_FAILED} ${error}`
  if (!response) return ''
  const took = response.took ? `, ${response.took}` : ''
  return `${response.title}${took}${response.passed ? '' : '. Checks failed'}`
}

/** What a screen reader hears after a row moved with Alt+Up or Alt+Down: where it went, "Orders: place 2 of 5". */
export function moveAnnouncement(name: string, place: number, of: number): string {
  return `${name}: place ${place} of ${of}`
}
