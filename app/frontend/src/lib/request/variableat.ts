// Opening a variable's card (VariableCard) from the keyboard. A {{variable}} in a text field or the code editor is
// text, not a control, so it cannot take focus: the caret placed inside it stands for it, and one key asks for its card.
// Before: the card opened only from Ctrl- or Cmd-click, which left a keyboard user with no way to it.
import { exprOfChip } from '$lib/code/chiphint'
import { templatePattern } from '$lib/code/highlight'

/** The key that opens the card of the variable the caret is in. Alt+Enter, as an editor's "show more here". */
export const SHOW_VARIABLE_KEY = 'Alt+Enter'

/** What is said when the key is pressed with the caret outside every variable. */
export const NO_VARIABLE_HERE = 'Put the caret inside a {{variable}}, then press Alt+Enter to see it.'

/** A {{variable}} in a text: the expression between its braces and where it sits. */
export interface VariableAt {
  expr: string
  from: number
  to: number
}

/** The variable the caret is in or touches (before its braces, inside them or just after), or null (an empty {{}} names nothing). The first wins where two touch. */
export function variableAt(text: string, caret: number): VariableAt | null {
  for (const m of text.matchAll(new RegExp(templatePattern.source, 'g'))) {
    const from = m.index ?? 0
    const to = from + m[0].length
    const expr = exprOfChip(m[0])
    if (expr && caret >= from && caret <= to) return { expr, from, to }
  }
  return null
}

/** Whether a key press is the "show this variable" key. Not while an input method is composing; not with Ctrl, Cmd or Shift, which are other shortcuts' (Ctrl+Enter sends). */
export function isShowVariableKey(e: { key: string; altKey: boolean; ctrlKey: boolean; metaKey: boolean; shiftKey: boolean; isComposing?: boolean; keyCode?: number }): boolean {
  return e.key === 'Enter' && e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey && !e.isComposing && e.keyCode !== 229
}
