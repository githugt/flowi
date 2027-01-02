// The screens that open as tabs: the sidebar's tool rail, the window's menu and the tab strip all
// name and draw them from this list.

import { changesCollection } from '$lib/collection/changes'

/**
 * The five areas the tools are grouped into, in the order every list shows them: the rail, the window menu, the native menu
 * and the command palette use these names and no others.
 * Before: about twenty destinations stood in one flat list, in an order of their own in each place.
 */
export const AREAS = ['Traffic', 'Automation', 'Library', 'Environments', 'Quality'] as const
export type Area = (typeof AREAS)[number]

export interface Screen {
  /** The tab's node: screen:<name>. */
  id: string
  title: string
  /** An Icon name. */
  icon: string
  /** The window menu's action that opens it. */
  menu: string
  /** Shown in the sidebar's tool rail. */
  rail: boolean
  /** The area it belongs to; none for Home, Settings and the pages about Flowi itself. */
  area?: Area
}

export const screens: Screen[] = [
  // Traffic first (the calls going through: served from examples, or recorded from the real API), then what runs by itself and where the time went.
  { id: 'screen:replayer', title: 'Replayer', icon: 'replay', menu: 'replayer', rail: true, area: 'Traffic' },
  { id: 'screen:record', title: 'Record', icon: 'record', menu: 'record', rail: true, area: 'Traffic' },
  { id: 'screen:workbench', title: 'Workbench', icon: 'table', menu: 'workbench', rail: true, area: 'Traffic' },
  { id: 'screen:webhooks', title: 'Webhooks', icon: 'bolt', menu: 'webhooks', rail: true, area: 'Traffic' },
  { id: 'screen:decoder', title: 'Decoder', icon: 'code', menu: 'decoder', rail: true, area: 'Traffic' },
  { id: 'screen:har', title: 'HAR viewer', icon: 'chart', menu: 'har', rail: true, area: 'Traffic' },
  { id: 'screen:schedules', title: 'Schedules', icon: 'clock', menu: 'schedules', rail: true, area: 'Automation' },
  { id: 'screen:destinations', title: 'Destinations', icon: 'bell', menu: 'destinations', rail: true, area: 'Automation' },
  { id: 'screen:ledger', title: 'Ledger', icon: 'ledger', menu: 'ledger', rail: true, area: 'Automation' },
  { id: 'screen:tracing', title: 'Tracing', icon: 'trace', menu: 'tracing', rail: true, area: 'Automation' },
  { id: 'screen:import', title: 'Import', icon: 'import', menu: 'import', rail: true, area: 'Library' },
  { id: 'screen:manager', title: 'Collections', icon: 'folder', menu: 'collections', rail: true, area: 'Library' },
  { id: 'screen:blueprints', title: 'Blueprints', icon: 'blueprint', menu: 'blueprints', rail: true, area: 'Library' },
  { id: 'screen:trash', title: 'Trash', icon: 'trash', menu: 'trash', rail: true, area: 'Library' },
  // What a request signs in with and talks to sits with the secrets and the environments they come from.
  { id: 'screen:secrets', title: 'Secrets', icon: 'key', menu: 'secrets', rail: true, area: 'Environments' },
  { id: 'screen:auths', title: 'Authentications', icon: 'auth', menu: 'auths', rail: true, area: 'Environments' },
  { id: 'screen:connections', title: 'Connections', icon: 'globe', menu: 'connections', rail: true, area: 'Environments' },
  { id: 'screen:database', title: 'Database browser', icon: 'database', menu: 'database', rail: true, area: 'Environments' },
  { id: 'screen:checks', title: 'API coverage & contract', icon: 'checks', menu: 'checks', rail: true, area: 'Quality' },
  { id: 'screen:compare', title: 'Compare', icon: 'layers', menu: 'compare', rail: true, area: 'Quality' },
  { id: 'screen:security', title: 'Security check', icon: 'shield', menu: 'security', rail: true, area: 'Quality' },
  { id: 'screen:settings', title: 'Settings', icon: 'settings', menu: 'settings', rail: true },
  { id: 'screen:home', title: 'Home', icon: 'home', menu: 'home', rail: false },
  { id: 'screen:welcome', title: 'Welcome', icon: 'flag', menu: 'welcome', rail: false },
  { id: 'screen:about', title: 'About', icon: 'info', menu: 'about', rail: false },
  { id: 'screen:envmanage', title: 'Manage environments', icon: 'key', menu: 'envmanage', rail: false, area: 'Environments' },
  { id: 'screen:envcompare', title: 'Compare environments', icon: 'key', menu: 'envcompare', rail: false, area: 'Environments' },
  { id: 'screen:telemetry', title: 'Usage reporting', icon: 'chart', menu: 'telemetry', rail: false },
]

/** The Run tab. Not in the list above: it opens from "Run…" on something, so there is nothing to "go to" without it. */
export const runnerScreen: Screen = { id: 'screen:runner', title: 'Run', icon: 'play', menu: 'runner', rail: false }

/** The screen a tab shows, if it is one. */
export const screenOf = (node: string): Screen | undefined => (node === runnerScreen.id ? runnerScreen : screens.find((s) => s.id === node))

/** The screens of an area, in the order of this list. */
export const screensOf = (area: Area, all: Screen[] = screens): Screen[] => all.filter((s) => s.area === area)

/** What a tool says on hover: its area, then its name, as the menus and the palette name it. */
export const areaTitle = (s: Screen): string => (s.area ? `${s.area}: ${s.title}` : s.title)

/** The icon in front of a tab's name when it is not a request or flow: a screen's own, a notebook's page, or the
 * comparison of a Changes tab. */
export const tabIconOf = (node: string): string | undefined =>
  screenOf(node)?.icon ?? (node.startsWith('notebook:') ? 'docs' : changesCollection(node) ? 'compare' : undefined)
