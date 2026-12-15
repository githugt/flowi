// What the open flow editor can do for the footer. The run inspector is in the footer and the flow's Run menu is in the editor,
// so the inspector's "Edit and re-run" reaches the run through here: the editor of a flow registers it while it is open.
// Before: the inspector was a child of the editor and was handed the function.

export interface FlowActions {
  /** Runs from a step with some variables changed; `from` is a saved run to read the earlier steps and variables from. */
  rerun: (step: string, vars: Record<string, string>, from?: string) => void
}

const open = new Map<string, FlowActions>()

/** Registers the actions of an open flow, and returns what takes them back when the editor goes. */
export function registerFlowActions(node: string, actions: FlowActions): () => void {
  open.set(node, actions)
  return () => {
    if (open.get(node) === actions) open.delete(node)
  }
}

/** The actions of an open flow, or undefined when its editor is not open. */
export function flowActions(node: string): FlowActions | undefined {
  return open.get(node)
}
