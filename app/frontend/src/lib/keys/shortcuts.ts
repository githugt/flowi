import { mainItems } from '$lib/menu/mainmenu'

/** The canvas gestures, which have no menu item. Before, only a toast that vanished explained them. */
export const CANVAS_GESTURES = [
  'Drag a step onto a line or between steps: move it there',
  'Drag a step into empty space: place it freely',
  'Drag from a port to a step: add a connection',
  'Shift-click: select several steps',
  'Delete: remove the selected steps (it turns Edit on)',
  '/ : add a step (it turns Edit on)',
  'Ctrl+G: group the selected steps',
  'Ctrl+A, Ctrl+C, Ctrl+V: select all, copy and paste steps',
  'Ctrl+Z, Ctrl+Shift+Z: undo and redo',
  'Double-click a strip: fold or unfold it',
  'Scroll wheel or pinch: zoom',
  'Ctrl+scroll or two-finger scroll: move the view (Shift+scroll sideways)',
]

/** One heading of the shortcut sheet and its lines. */
export interface ShortcutGroup {
  title: string
  lines: string[]
}

// Which heading a key of the window goes under; the first that matches, and the window's own for the rest.
const HEADINGS: [string, RegExp][] = [
  ['In the sidebar', /sidebar row|in the sidebar/],
  ['Requests, flows and responses', /request|response|run the flow|section|variable/i],
]

/** The shortcut sheet as groups: the keys by where they work, then the canvas gestures. */
export function shortcutGroups(mac: boolean): ShortcutGroup[] {
  const text = shortcutSheet(mac)
  const [window, , canvas] = text.split('\n\n')
  const heading = (line: string) => HEADINGS.find(([, words]) => words.test(line))?.[0] ?? 'In the window'
  const keys = window.split('\n')
  return [
    ...['In the window', 'Requests, flows and responses', 'In the sidebar'].map((title) => ({ title, lines: keys.filter((l) => heading(l) === title) })),
    { title: 'On the flow canvas', lines: canvas.split('\n').map((l) => l.replace(/^· /, '')) },
  ]
}

/** The groups with only the lines that hold every word of the query (case does not matter); empty groups go. */
export function filterShortcuts(groups: ShortcutGroup[], query: string): ShortcutGroup[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (!words.length) return groups
  return groups.map((g) => ({ ...g, lines: g.lines.filter((l) => words.every((w) => l.toLowerCase().includes(w))) })).filter((g) => g.lines.length)
}

/** The text of the shortcut sheet: the menu shortcuts, tab keys, then the canvas gestures. */
export function shortcutSheet(mac: boolean): string {
  const key = (s: string) => (mac ? s.replace('Ctrl+Shift+', '⇧⌘').replace('Ctrl+', '⌘') : s)
  const lines = mainItems.filter((i) => i.shortcut).map((i) => `${key(i.shortcut!)}   ${i.label}`)
  lines.push(`${mac ? '⌘' : 'Ctrl+'}Enter   Send the request`)
  lines.push(`${mac ? '⌘' : 'Ctrl+'}Enter   With a flow in front: run the flow`)
  lines.push(`${mac ? '⌘' : 'Ctrl+'}S   Save the request, flow or environment in front`)
  lines.push(`${mac ? '⌘' : 'Ctrl+'}1 … 9   Go to the first to ninth tab`)
  lines.push('Ctrl+Tab, Ctrl+Shift+Tab   Next and previous tab')
  lines.push(`${mac ? '⌘' : 'Ctrl+'}L   Go to the address of the request`)
  lines.push(`${mac ? '⌥' : 'Alt+'}1 … 9   Open the first to ninth section of the request`)
  lines.push(`${mac ? '⌥' : 'Alt+'}Enter   With the caret in a {{variable}} of the address, a header, a query value or a body: show what it is and set it (Esc closes the card)`)
  lines.push('F6   Move between the request and its response')
  lines.push(`${mac ? '⌘' : 'Ctrl+'}F   Search the response body (with the response in front)`)
  lines.push('Left and Right on the section tabs: the next and previous section')
  lines.push('Up, Down, Home, End and typing a name, in the sidebar: move through the rows and section headings (Right and Left unfold and fold)')
  lines.push('Space, Shift+Up, Shift+Down on a sidebar row: mark it, or the rows between; Enter opens it')
  lines.push('F2, Delete on a sidebar row: rename it, delete it (it asks first)')
  lines.push('Alt+Up, Alt+Down on a sidebar row: move it up or down among the rows beside it')
  lines.push('Menu key, Shift+F10 on a sidebar row: its menu')
  lines.push(`${mac ? '⌥⌘' : 'Ctrl+Alt+'}S   Save every open document`)
  lines.push(`${mac ? '⌘' : 'Ctrl+'}B   Fold or unfold the sidebar`)
  lines.push(`${mac ? '⌘' : 'Ctrl+'}+ , − , 0   Zoom the window in, out, back to normal`)
  lines.push('?   This list')
  return [lines.join('\n'), 'On the flow canvas', CANVAS_GESTURES.map((g) => '· ' + g).join('\n')].join('\n\n')
}

/** What a key press means for the tabs and the sheet, or '' when it is none of them. `typing` is true in a text field. */
export function windowKeyAction(e: { key: string; code?: string; ctrlKey: boolean; metaKey: boolean; altKey: boolean; shiftKey: boolean }, typing: boolean): string {
  // Alt changes the letter a key types on a Mac, so Save all is matched by the key's place.
  if ((e.ctrlKey || e.metaKey) && e.altKey && !e.shiftKey && (e.code === 'KeyS' || e.key.toLowerCase() === 's')) return 'save-all'
  // Before: tabs cycled only with Ctrl+Shift+] and [, which need AltGr on many keyboard layouts; Ctrl+Tab and Ctrl+1..9 did nothing.
  if (e.ctrlKey && !e.altKey && !e.metaKey && e.key === 'Tab') return e.shiftKey ? 'previous-tab' : 'next-tab'
  if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && /^[1-9]$/.test(e.key)) return 'tab-' + e.key
  if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'b') return 'toggle-sidebar'
  if (!typing && !e.ctrlKey && !e.metaKey && !e.altKey && e.key === '?') return 'shortcuts'
  return ''
}
