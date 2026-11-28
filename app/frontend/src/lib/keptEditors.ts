// What a code editor leaves behind when it goes away, by the key its owner gave it: the undo history, the caret and the
// scroll, so switching to another tab and back does not start the text's undo over. It is used only when the text is
// the one it was left with (an outside change makes the old history point at nothing).
// Before: every tab switch remounted the editor with an empty undo history.
export interface KeptEditor {
  doc: string
  history: unknown
  selection: unknown
  scroll: number
}

export const keptEditors = new Map<string, KeptEditor>()

/** Forgets what editors kept under keys that start with prefix (a node whose tab was closed). */
export function forgetKeptEditors(prefix: string) {
  for (const k of [...keptEditors.keys()]) if (k.startsWith(prefix)) keptEditors.delete(k)
}
