// The tools both the sidebar's bottom row and the folded rail show: a few stay as icons, Settings stays last, and the rest
// are named in a menu. One list for both, so the rail is no longer a column of seventeen icons that runs off the window.
// Before: the folded rail listed every tool as its own icon, with no overflow.
import { screens, type Screen } from './screens'

/** The tools kept as icons, in order. */
export const PINNED_TOOLS = ['screen:import', 'screen:manager', 'screen:secrets', 'screen:replayer', 'screen:checks']

export interface RailTools {
  pinned: Screen[]
  more: Screen[]
  settings: Screen | undefined
}

/** Splits the tools that sit on a rail into the icons, the ones under ⋯, and Settings. */
export function railTools(all: Screen[] = screens): RailTools {
  const rail = all.filter((s) => s.rail)
  return {
    pinned: rail.filter((s) => PINNED_TOOLS.includes(s.id)),
    more: rail.filter((s) => !PINNED_TOOLS.includes(s.id) && s.id !== 'screen:settings'),
    settings: rail.find((s) => s.id === 'screen:settings'),
  }
}

/** How long the pointer rests on the folded rail before the tree opens by itself; a click opens it at once. */
export const HOVER_OPEN_MS = 150
