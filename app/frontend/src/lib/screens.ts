// The screens that open as tabs: the sidebar's tool rail, the window's menu and the tab strip all
// name and draw them from this list.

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
}

export const screens: Screen[] = [
  { id: 'screen:import', title: 'Import', icon: 'import', menu: 'import', rail: true },
  { id: 'screen:manager', title: 'Collections', icon: 'folder', menu: 'collections', rail: true },
  { id: 'screen:secrets', title: 'Secrets', icon: 'key', menu: 'secrets', rail: true },
  { id: 'screen:schedules', title: 'Schedules', icon: 'clock', menu: 'schedules', rail: true },
  { id: 'screen:replayer', title: 'Replayer', icon: 'replay', menu: 'replayer', rail: true },
  { id: 'screen:checks', title: 'Checks', icon: 'checks', menu: 'checks', rail: true },
  { id: 'screen:tracing', title: 'Tracing', icon: 'trace', menu: 'tracing', rail: true },
  { id: 'screen:auths', title: 'Authentications', icon: 'auth', menu: 'auths', rail: true },
  { id: 'screen:connections', title: 'Connections', icon: 'globe', menu: 'connections', rail: true },
  { id: 'screen:blueprints', title: 'Blueprints', icon: 'blueprint', menu: 'blueprints', rail: true },
  { id: 'screen:trash', title: 'Trash', icon: 'trash', menu: 'trash', rail: true },
  { id: 'screen:settings', title: 'Settings', icon: 'settings', menu: 'settings', rail: true },
  { id: 'screen:home', title: 'Home', icon: 'home', menu: 'home', rail: false },
  { id: 'screen:welcome', title: 'Welcome', icon: 'home', menu: 'welcome', rail: false },
  { id: 'screen:about', title: 'About', icon: 'home', menu: 'about', rail: false },
  { id: 'screen:envmanage', title: 'Manage environments', icon: 'key', menu: 'envmanage', rail: false },
  { id: 'screen:envcompare', title: 'Compare environments', icon: 'key', menu: 'envcompare', rail: false },
  { id: 'screen:telemetry', title: 'Telemetry', icon: 'chart', menu: 'telemetry', rail: false },
]

/** The Run tab. Not in the list above: it opens from "Run…" on something, so there is nothing to "go to" without it. */
export const runnerScreen: Screen = { id: 'screen:runner', title: 'Run', icon: 'play', menu: 'runner', rail: false }

/** The screen a tab shows, if it is one. */
export const screenOf = (node: string): Screen | undefined => (node === runnerScreen.id ? runnerScreen : screens.find((s) => s.id === node))
