// The small UI state of an open editor that should survive switching to another tab and back: the section chosen,
// the hook mode of the next send, the replay bar, and what the response pane was showing. A tab switch remounts the editor, so the state is kept here by node.
// Before: each of these went back to its first value on every switch, and "Run no hooks" was silently forgotten.
import type { ExampleDoc } from './types'

export interface NodeUi {
  /** The request section chosen ('' for the first). */
  section: string
  /** The section of a flow step's settings chosen ('' for the first). */
  stepSection: string
  /** The hook mode of the next send: all, none, skip-pre or skip-post. */
  hooks: string
  /** The replay bar is open. */
  replay: boolean
  /** The response pane: the tab, how the body is shown, the search, the picked node and how far it is scrolled. */
  respTab: string
  /** Which part of the response is in front: '' (the body) or 'headers'. */
  respSection: string
  respFormat: string
  respQuery: string
  respPicked: string
  respScroll: number
  /** The tree's folds: which response they are for, Expand all or Collapse all, and the branches changed by hand. */
  respFold: { at: string; all: boolean | null; open: Record<string, boolean> } | null
  /** The send the response is compared with, picked from the sends of the request (its id; 0 for the nearest good one). */
  respBaseline: number
  /** The response tree shows only what changed since the last good response. */
  respOnlyChanges: boolean
  /** The example open in the Examples tab, with what was typed in it and not saved yet; absent when the list is shown. */
  example?: { name: string; draft: ExampleDoc | null }
}

const state = new Map<string, NodeUi>()
const fresh = (): NodeUi => ({ section: '', stepSection: '', hooks: 'all', replay: false, respTab: '', respSection: '', respFormat: '', respQuery: '', respPicked: '', respScroll: 0, respFold: null, respOnlyChanges: false, respBaseline: 0 })

/** The state of a node: a copy, so a caller changes it only through setNodeUi. */
export function nodeUi(node: string): NodeUi {
  return { ...(state.get(node) ?? fresh()) }
}

/** Changes some of a node's state. */
export function setNodeUi(node: string, patch: Partial<NodeUi>) {
  state.set(node, { ...(state.get(node) ?? fresh()), ...patch })
}

/** Forgets a node, when its tab is closed or its file goes. */
export function forgetNodeUi(node: string) {
  state.delete(node)
}
