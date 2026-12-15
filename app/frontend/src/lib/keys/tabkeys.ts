// The arrow keys of a tab bar. Left and Right move along a bar (wrapping round) and Home and End jump to the ends; Up and
// Down are left to the page, which scrolls with them. A list of tabs down the side takes Up and Down instead.
import { radioKeyTarget } from '$lib/ui/radiogroup'

/** The index a key moves to among `length` tabs, or null when the key is not for the bar. */
export function tabKeyTarget(key: string, index: number, length: number, vertical = false): number | null {
  const across = vertical ? ['ArrowLeft', 'ArrowRight'] : ['ArrowUp', 'ArrowDown']
  if (index < 0 || across.includes(key)) return null
  return radioKeyTarget(key, index, length)
}
