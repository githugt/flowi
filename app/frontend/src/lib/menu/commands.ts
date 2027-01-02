// The command palette's list: what the window's menu can do, by name, so it can be reached from the keyboard
// without knowing where it lives. Each command runs through app.onMenu, the one place a menu item is handled.
import { collectionOfRow } from '$lib/collection/collectionpage'
import { areaTitle, screens } from '$lib/app/screens'
import { fold } from '$lib/format/fold'
import { SIDEBAR_MODES } from '$lib/tree/sidebar'
import { hasLabelTerms, labelText, labelsMatch, parseQuery, type FilterContext } from '$lib/tree/devstatus'
import type { StatusMark, TreeNode } from '$lib/app/types'

export interface Command {
  id: string
  title: string
  /** The shortcut shown beside it, if it has one. */
  keys: string
  icon: string
  run: () => void
  /** Where an item lives ("Petstore › Pets"), matched by the query but shown quietly beside the title. */
  detail?: string
  /** A request or flow: its development status and tags (its folders' included), which a search reads too. */
  status?: StatusMark | null
  tags?: string[] | null
  /** The kind of request (http, grpc, message, db, file) or flow, for `type:`. */
  type?: string
  /** "Collection / folder", for `in:`. */
  where?: string
  /** The tree row, for `has:problems`. */
  node?: string
}

/**
 * The words of the query must all appear in the title, where it lives, or the item's status and tags; titles that start
 * with the query come first. `tag:smoke` (or `#smoke`) and `status:review` ask for those, so only items can answer them.
 */
export function filterCommands(commands: Command[], query: string, ctx: FilterContext = {}): Command[] {
  const q = parseQuery(query)
  const words = q.words
  if (!words.length && !hasLabelTerms(q)) return commands
  const matching = commands.filter((c) => (!hasLabelTerms(q) || labelsMatch({ ...c, id: c.node }, q, ctx)) && words.every((w) => fold(`${c.title} ${c.detail ?? ''} ${labelText(c)}`).includes(w)))
  const first = words[0] ?? ''
  const starts = (c: Command) => !!first && fold(c.title).startsWith(first)
  return [...matching.filter(starts), ...matching.filter((c) => !starts(c))]
}

export const isMac = () => navigator.platform.toLowerCase().includes('mac')
// The shortcuts of the window menu (menu.go), written for the platform.
const shortcut = (mac: string, other: string) => (isMac() ? mac : other)

/** What the window knows that decides which commands make sense now. */
export interface PaletteContext {
  environments: string[]
  /** The environment in use, "" for none. */
  selected: string
  themes: string[]
  theme: string
  /** A request is open, so sending has something to send. */
  canSend: boolean
  /** A flow is open, so its run inspector has something to show. */
  canInspect?: boolean
  selectEnvironment: (name: string) => void
  setTheme: (name: string) => void
  /** The flow in front, for the commands that name it. */
  flowName?: string
  /** Secrets are blurred on screen. Both fields are left out where the window cannot say. */
  hideSensitive?: boolean
  setHideSensitive?: (on: boolean) => void
  /** The view now, and how to change it: the palette can always say "Switch to Advanced", even with the switch hidden. */
  advanced?: boolean
  setView?: (v: 'simple' | 'advanced') => void
}

function environmentCommands(ctx: PaletteContext): Command[] {
  const use = (name: string, title: string): Command => ({ id: 'env:' + name, title, keys: '', icon: 'variables', run: () => ctx.selectEnvironment(name) })
  const others = ctx.environments.filter((n) => n !== ctx.selected).map((n) => use(n, `Use environment ${n}`))
  return ctx.selected ? [...others, use('', 'Use no environment')] : others
}

function themeCommands(ctx: PaletteContext): Command[] {
  return ctx.themes
    .filter((t) => t !== ctx.theme)
    .map((t) => ({ id: 'theme:' + t, title: `Theme: ${t}`, keys: '', icon: 'palette', run: () => ctx.setTheme(t) }))
}

/** The commands, built each time the palette opens so the shortcuts read right for the platform. */
export function commandList(onMenu: (action: string) => void, ctx: PaletteContext): Command[] {
  const act = (id: string, title: string, keys: string, icon: string): Command => ({ id, title, keys, icon, run: () => onMenu(id) })
  const opens = screens.map((s) => act(s.menu, s.area ? areaTitle(s) : `Open ${s.title}`, s.menu === 'import' ? shortcut('⌘I', 'Ctrl+I') : s.menu === 'settings' ? shortcut('⌘,', 'Ctrl+,') : '', s.icon))
  return [
    act('new-request', 'New request', shortcut('⌘N', 'Ctrl+N'), 'plus'),
    act('new-flow', 'New flow', shortcut('⇧⌘N', 'Ctrl+Shift+N'), 'plus'),
    ...(ctx.canSend ? [act('send', 'Send the request', shortcut('⌘↵', 'Ctrl+Enter'), 'send')] : []),
    ...(ctx.canSend ? [act('panel:Code', 'Show the snippet of the request', '', 'codefile')] : []),
    ...(ctx.canSend ? [act('show-results', 'Show results: what the checks, extractions and outcomes do with the response', '', 'checks')] : []),
    act('run-in-ci', 'Run in CI…: the command, a JUnit report, GitHub Actions and GitLab CI', '', 'play'),
    ...(ctx.canInspect ? [act('run-flow', 'Run flow', shortcut('⌘↵', 'Ctrl+Enter'), 'send')] : []),
    ...(ctx.canInspect
      ? [act('load-test', `Load test: ${ctx.flowName ?? 'this flow'}`, '', 'bolt'), act('schedule-flow', `Run on a schedule: ${ctx.flowName ?? 'this flow'}`, '', 'clock'), act('run-over-data', `Run over data: ${ctx.flowName ?? 'this flow'}`, '', 'play')]
      : []),
    ...(ctx.canInspect ? [act('show-run-inspector', 'Show run inspector: what the last run did, step by step', '', 'search')] : []),
    act('build-flow', 'Build a flow that reaches a request…', '', 'bulb'),
    act('review-changes', 'Quality: Review changes (what differs from the last commit)', '', 'checks'),
    act('activity', 'Activity: what is running now, and what just finished', '', 'bolt'),
    act('jump', 'Find anything: requests, flows, variables, schedules', shortcut('⌘K', 'Ctrl+K'), 'search'),
    act('filter-sidebar', 'Filter the sidebar', '', 'search'),
    act('shortcuts', 'Keyboard shortcuts', '?', 'search'),
    act('save-all', 'Save all open documents', shortcut('⌥⌘S', 'Ctrl+Alt+S'), 'save'),
    act('toggle-sidebar', 'Fold or unfold the sidebar', shortcut('⌘B', 'Ctrl+B'), 'list'),
    ...SIDEBAR_MODES.map((m) => act('sidebar-mode:' + m.id, m.title, '', 'settings')),
    act('close-tab', 'Close tab', shortcut('⌘W', 'Ctrl+W'), 'trash'),
    act('reopen-tab', 'Reopen closed tab', shortcut('⇧⌘T', 'Ctrl+Shift+T'), 'replay'),
    act('next-tab', 'Next tab', shortcut('⇧⌘]', 'Ctrl+Shift+]'), 'down'),
    act('previous-tab', 'Previous tab', shortcut('⇧⌘[', 'Ctrl+Shift+['), 'up'),
    ...(ctx.setHideSensitive
      ? [{ id: 'hide-sensitive', title: ctx.hideSensitive ? 'Show secrets on screen again' : 'Blur secrets on screen (talk or screenshot mode)', keys: '', icon: 'auth', run: () => ctx.setHideSensitive?.(!ctx.hideSensitive) }]
      : []),
    ...(ctx.setView
      ? [{ id: 'view', title: ctx.advanced ? 'Switch to the Simple view' : 'Switch to the Advanced view', keys: '', icon: 'settings', run: () => ctx.setView?.(ctx.advanced ? 'simple' : 'advanced') }]
      : []),
    ...environmentCommands(ctx),
    ...themeCommands(ctx),
    ...opens,
  ]
}

/**
 * One command for each collection that opens its overview page ("Overview of Petstore"), so the page is reached from
 * the keyboard and not only from the sidebar row's menu.
 */
export function overviewCommands(roots: TreeNode[], open: (collection: string, label: string) => void): Command[] {
  return roots
    .filter((n) => n.kind === 'collection')
    .map((n) => ({ id: 'overview:' + n.id, title: `Overview of ${n.label}`, keys: '', icon: 'list', run: () => open(collectionOfRow(n), n.label) }))
}

const ITEM_ICON: Record<string, string> = { request: 'send', flow: 'flow', environment: 'variables' }

/**
 * The requests, flows and environments of the workspace as commands that open them, so one box reaches both an
 * action and an item. `openTabs` (node ids, newest first) lead, so an empty box offers what was just in use.
 * Before: Cmd+Shift+P found commands only, and Cmd+K narrowed the tree: two boxes, neither reaching both.
 */
export function itemCommands(roots: TreeNode[], openTabs: string[], open: (n: TreeNode) => void): Command[] {
  const found: { node: TreeNode; where: string }[] = []
  const walk = (nodes: TreeNode[], where: string[]) => {
    for (const n of nodes) {
      if (ITEM_ICON[n.kind]) found.push({ node: n, where: where.join(' › ') })
      if (n.children?.length) walk(n.children, [...where, n.label])
    }
  }
  walk(roots, [])
  const rank = (id: string) => {
    const i = openTabs.indexOf(id)
    return i < 0 ? Number.MAX_SAFE_INTEGER : i
  }
  return found
    .map((f, order) => ({ ...f, order }))
    .sort((a, b) => rank(a.node.id) - rank(b.node.id) || a.order - b.order)
    .map(({ node, where }) => ({
      id: 'item:' + node.id,
      title: node.kind === 'request' && node.method ? `${node.method} ${node.label}` : node.label,
      keys: '',
      icon: ITEM_ICON[node.kind],
      detail: where,
      status: node.status,
      tags: node.tags,
      type: node.type,
      where: where.replaceAll(' › ', ' / '),
      node: node.id,
      run: () => open(node),
    }))
}
