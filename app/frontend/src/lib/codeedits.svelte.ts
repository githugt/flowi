// Text typed in a flow's Code view that has not been applied yet.
//
// The Code view keeps what is typed until Apply, so the flow's own state (what Save, Run and closing the tab look at)
// does not know about it. Each Code view with such text registers a way to apply it here, and Save, Run and the tab
// close ask for it to be applied first, or count it as an unsaved change.
// Before: the text was invisible to all three until Apply was pressed: Save stayed grey, Ctrl+S saved the old flow, Run
// ran the old flow and a tab with typed code closed without a question.

const waiting = $state<Record<string, () => Promise<boolean>>>({})

export const codeEdits = {
  /** Registers how to apply the text typed for this flow, or (with null) says there is none. */
  set(node: string, apply: (() => Promise<boolean>) | null) {
    if (apply) waiting[node] = apply
    else delete waiting[node]
  },

  /** True while this flow has typed code that is not applied. */
  has(node: string): boolean {
    return node in waiting
  },

  /** Applies the typed code. True when there is nothing left to apply, false when it has problems the person must fix. */
  async settle(node: string): Promise<boolean> {
    const apply = waiting[node]
    return apply ? apply() : true
  },
}
