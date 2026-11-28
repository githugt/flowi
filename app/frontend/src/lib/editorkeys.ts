// Keys of the request window that need no mouse: Ctrl+L goes to the address, Alt+1..9 opens the nth section, F6 moves
// between the request and its response, and Ctrl+F inside the response goes to its search box.
// Before: a section, the address and the response could only be reached by clicking (or by tabbing through every field).

export interface EditorKey {
  key: string
  code?: string
  ctrlKey: boolean
  metaKey: boolean
  altKey: boolean
  shiftKey: boolean
  isComposing?: boolean
}

/** What the press means: 'address', 'section-1'…'section-9', 'pane' (F6) or '' when it is none of them. */
export function editorKeyAction(e: EditorKey): string {
  if (e.isComposing) return ''
  const accel = e.ctrlKey || e.metaKey
  if (accel && !e.altKey && !e.shiftKey && (e.key.toLowerCase() === 'l' || e.code === 'KeyL')) return 'address'
  // Alt changes what a digit types on a Mac, so the key's place is read first.
  if (e.altKey && !accel && !e.shiftKey) {
    const digit = /^Digit([1-9])$/.exec(e.code ?? '')?.[1] ?? (/^[1-9]$/.test(e.key) ? e.key : '')
    if (digit) return 'section-' + digit
  }
  if (e.key === 'F6' && !accel && !e.altKey) return 'pane'
  return ''
}

/** True when the press is Ctrl+F (Cmd+F), which opens a search box. */
export function isFindKey(e: EditorKey): boolean {
  return (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && (e.key.toLowerCase() === 'f' || e.code === 'KeyF')
}
