// The keys of the strip of open tabs. The strip is one tab stop: Left and Right move focus between the tabs (wrapping
// round), Home and End go to the ends, Enter and Space choose the tab in focus (the button does that itself), and
// Delete closes it. Choosing is separate from moving, as a click is: a tab holds a whole editor.
// Before: every tab and every close button was a tab stop, so ten tabs took about 46 Tab presses to get past.
import { tabKeyTarget } from './lib/tabkeys'

export type StripKey = { kind: 'focus'; index: number } | { kind: 'close'; index: number }

/** What a key does in the strip when the tab at `index` of `length` has focus; null when the page keeps the key. */
export function stripKey(key: string, index: number, length: number, mods: { ctrl?: boolean; alt?: boolean; meta?: boolean; shift?: boolean } = {}): StripKey | null {
  if (index < 0 || index >= length || mods.ctrl || mods.alt || mods.meta || mods.shift) return null
  if (key === 'Delete') return { kind: 'close', index }
  const to = tabKeyTarget(key, index, length)
  return to === null ? null : { kind: 'focus', index: to }
}

/** The tab that takes focus when the tab at `index` closes: the one after it, else the one before; null when none is left. */
export function afterClose(index: number, length: number): number | null {
  if (length < 2 || index < 0 || index >= length) return null
  return index < length - 1 ? index + 1 : index - 1
}

/** The tab with the tab stop: the one with focus while focus is in the strip, else the one in front, else the first. */
export function tabStop(nodes: string[], focused: string | null, active: string | null): string | undefined {
  if (focused !== null && nodes.includes(focused)) return focused
  if (active !== null && nodes.includes(active)) return active
  return nodes[0]
}
