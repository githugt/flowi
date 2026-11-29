// Getting what is typed written before an action that uses it.
//
// Several fields write when the person leaves them (a change event) or after a pause (a debounce): the multipart parts,
// the JSON-RPC method and id, the expected status, the outcome rules. A shortcut pressed with the cursor still in one
// of them (Ctrl+Enter to send, Ctrl+S to save) arrives before either, so the request went out, or was saved, with the
// old value. `settleEdits` writes them first, without taking the focus away.
// Before: the keys acted on the last value Go had.

import { flushAllDebounced } from './debounce'

type Field = HTMLInputElement | HTMLTextAreaElement

const atFocus = new WeakMap<Element, string>()

function isField(el: Element | null): el is Field {
  return el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement
}

/** Starts noting what each field held when it was focused or last committed. Safe to call twice. */
let watching = false
export function watchEdits(doc: Document = document): void {
  if (watching) return
  watching = true
  const note = (e: Event) => {
    if (isField(e.target as Element)) atFocus.set(e.target as Element, (e.target as Field).value)
  }
  doc.addEventListener('focusin', note, true)
  doc.addEventListener('change', note, true)
}

/** Gives the focused field the change event it would get when left, if its text differs from when it was entered. */
export function commitFocusedField(doc: Document = document): boolean {
  const el = doc.activeElement
  if (!isField(el)) return false
  const before = atFocus.get(el)
  if (before === undefined || before === el.value) return false
  atFocus.set(el, el.value)
  el.dispatchEvent(new Event('change', { bubbles: true }))
  return true
}

/**
 * Writes the edit in the focused field and every edit waiting on a pause, then lets the calls they made go out before
 * the caller's own: the calls reach Go in the order they were made.
 */
export async function settleEdits(doc: Document = document): Promise<void> {
  const changed = commitFocusedField(doc)
  const flushed = flushAllDebounced() > 0
  if (changed || flushed) await new Promise<void>((resolve) => setTimeout(resolve, 0))
}
