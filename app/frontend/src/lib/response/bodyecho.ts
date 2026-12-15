// The text of a request's body goes to Go on every keystroke, and Go no longer sends it back: the view that follows
// an edit of the text says `bodyKept` and leaves it out, because the window just sent it. The window puts back the text
// it last sent.
// Before: each keystroke sent the body to Go and received it again, 3 to 4 MB of JSON per key for a 1 MB body.
import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'

interface Echo {
  node: string
  bodyKept?: string | null
  current: { Body: { JSON: string; Text: string } }
}

// The text last sent for each open request. Only a view that says bodyKept reads it, and one comes only after a send.
const sent = new Map<string, string>()

/** Sets the text of a request's text body; use it for every write of the body's text, so the echo can be completed. */
export function setBodyText(node: string, text: string) {
  sent.set(node, text)
  return RequestService.SetBodyText(node, text)
}

/** Forgets what was sent for a request that is closed. */
export function forgetBodyText(node: string) {
  sent.delete(node)
}

/**
 * Completes the echo of an edit of the body's text with the text the window sent, or with the text it held when none was
 * sent from here. Any other view is as it is.
 */
export function keepBody<V extends Echo>(next: V, held: V | undefined): V {
  const field = next.bodyKept
  if (!field) return next
  const text = sent.get(next.node) ?? (field === 'json' ? held?.current.Body.JSON : held?.current.Body.Text) ?? ''
  if (field === 'json') next.current.Body.JSON = text
  else next.current.Body.Text = text
  return next
}
