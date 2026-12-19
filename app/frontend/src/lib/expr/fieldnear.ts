// Whether a help "?" has something to type into after it, in the same scrolling pane: the expression help opens beside
// the window, away from such a field, so it can be read while writing. With none (an empty list that only has an "Add"
// button, a note on its own), there is nothing to keep in view and the help opens under the "?" instead.

/** What a person can type into. */
export const EDITABLE = 'input:not([type="checkbox"]):not([type="radio"]):not([type="button"]):not([type="hidden"]):not([type="file"]), textarea, [contenteditable="true"]'

/** The nearest ancestor that scrolls: the pane the "?" is in. */
export function scrollPane(el: HTMLElement): HTMLElement | null {
  for (let p = el.parentElement; p; p = p.parentElement) {
    const overflow = getComputedStyle(p).overflowY
    if (overflow === 'auto' || overflow === 'scroll') return p
  }
  return null
}

/** Whether a visible field sits level with or below the element, in its pane (or in the page, when no pane scrolls). */
export function fieldBelow(el: HTMLElement): boolean {
  const top = el.getBoundingClientRect().top
  const root = scrollPane(el) ?? document.body
  return Array.from(root.querySelectorAll<HTMLElement>(EDITABLE)).some((f) => f.getClientRects().length > 0 && f.getBoundingClientRect().top >= top - 2)
}
