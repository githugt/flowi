// The tools both the sidebar's bottom row and the folded rail show: a few stay as icons, Settings stays last, and the rest
// are named in a menu. One list for both, so the rail is no longer a column of seventeen icons that runs off the window.
// Before: the folded rail listed every tool as its own icon, with no overflow.
import { AREAS, areaTitle, screens, type Screen } from '$lib/app/screens'
import { changesCollection } from '$lib/collection/changes'

export { areaTitle }

/** The tools kept as icons, in order. */
export const PINNED_TOOLS = ['screen:import', 'screen:manager', 'screen:secrets', 'screen:replayer', 'screen:checks']

export interface RailTools {
  pinned: Screen[]
  more: Screen[]
  settings: Screen | undefined
}

/** The tools in the order of the four areas (Runner, Build, Environments, Quality); inside an area the list's own order. */
export function byArea(list: Screen[]): Screen[] {
  const rank = (s: Screen) => (s.area ? AREAS.indexOf(s.area) : AREAS.length)
  return [...list].sort((a, b) => rank(a) - rank(b))
}

/** Where a tool starts a new area in a list already in area order: the area's name, else nothing. */
export function areaHeading(list: Screen[], i: number): string | undefined {
  const area = list[i]?.area
  return area && list[i - 1]?.area !== area ? area : undefined
}

/** Splits the tools that sit on a rail into the icons, the ones under ⋯, and Settings. */
export function railTools(all: Screen[] = screens): RailTools {
  const rail = all.filter((s) => s.rail)
  return {
    pinned: PINNED_TOOLS.flatMap((id) => rail.filter((s) => s.id === id)),
    more: byArea(rail.filter((s) => !PINNED_TOOLS.includes(s.id) && s.id !== 'screen:settings')),
    settings: rail.find((s) => s.id === 'screen:settings'),
  }
}

// One colour for each tool, so the Tools section is a run of the loader's spectrum (SendLine) instead of a column of grey icons. They are the strong icon
// colours of app.css (--ic-*; the --st-* label colours are too pale for a thin stroke), taken in the loader's order down the list, so neighbours differ. A tool's
// colour comes from its place in the full list (Advanced), not the one being shown, so Secrets is the same colour in Simple. Red is left out: it means fail.
// Before: the four areas had a colour each (blue, teal, purple, sky), and the tools inside an area all looked the same.
const SPECTRUM = ['pink', 'amber', 'green', 'teal', 'sky', 'blue', 'purple']

/** The colour of a tool's icon as a CSS value (`var(--ic-green)`), or undefined for a screen that is not in the Tools list. */
export function toolTone(id: string, all: Screen[] = screens): string | undefined {
  const { pinned, more } = railTools(all)
  const at = byArea([...pinned, ...more]).findIndex((s) => s.id === id)
  return at < 0 ? undefined : `var(--ic-${SPECTRUM[at % SPECTRUM.length]})`
}

/** The colour of "Review changes", which is a row of the Tools section without being a screen of the list. */
export const CHANGES_TONE = 'var(--ic-green)'

/**
 * The colour of a tab's icon: the one its row has in the sidebar, so a tool is known by it in both places.
 * Before: the sidebar's tools were coloured and their tabs grey.
 */
export const tabToneOf = (node: string): string | undefined => (changesCollection(node) ? CHANGES_TONE : toolTone(node))

/** A run of the Tools section: an area's name and its tools. */
export interface ToolGroup {
  area: string
  tools: Screen[]
}

/**
 * What the sidebar's Tools section lists: the tools of each area under its name, Runner first. Settings is not among them:
 * it is the gear at the foot of the sidebar. Simple keeps Secrets.
 * Before: the sidebar had a row of icons for five tools and a ⋯ menu for the rest.
 */
export function toolGroups(advanced: boolean, all: Screen[] = screens): ToolGroup[] {
  const { pinned, more } = railTools(all)
  const listed = byArea([...pinned, ...more]).filter((s) => advanced || s.id === 'screen:secrets')
  const groups: ToolGroup[] = []
  for (const s of listed) {
    const last = groups[groups.length - 1]
    if (last && last.area === s.area) last.tools.push(s)
    else groups.push({ area: s.area ?? '', tools: [s] })
  }
  return groups
}

/** How long the pointer rests on the folded rail before the tree opens by itself; a click opens it at once. */
export const HOVER_OPEN_MS = 150
