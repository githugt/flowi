// The Unicode marks the app's strings begin with (✓ ✗ ✕ ⚠ ▲) and the icon each is drawn as. A glyph is the font's, so ⚠ may come out as an
// emoji and a ✓ is a different weight in every typeface; Mark.svelte draws the icon instead.
const ICON_OF: Record<string, string> = { '✓': 'check', '✔': 'check', '✗': 'close', '✕': 'close', '✖': 'close', '⚠': 'alert', '▲': 'alert' }

/** Splits a leading mark off a string: `{ icon: 'check', rest: '3 of 3 passed' }` for "✓ 3 of 3 passed"; no icon when it begins with none. */
export function splitMark(text: string): { icon: string; rest: string } {
  const first = [...text][0] ?? ''
  const icon = ICON_OF[first]
  return icon ? { icon, rest: text.slice(first.length).replace(/^\s+/, '') } : { icon: '', rest: text }
}
