// What the flow canvas tells its parent: one typed object instead of a prop per callback. A callback the parent leaves
// out is a thing the canvas does not offer (no `onadd`, no + beside the cards; no `ontoolbar`, no toolbar).
import type { GroupBox } from '$lib/app/types'
import type { WireKind, WireTarget } from './wiretargets'

export type GroupOp = 'fold' | 'rename' | 'colour' | 'note' | 'ungroup' | 'add' | 'skip' | 'delete'

/** Where the canvas is panned and zoomed to. */
export interface CanvasView {
  x: number
  y: number
  k: number
}

export interface DragInfo {
  unit: string // the dragged unit
  step: string // the dragged step: the lifted card, or the unit's first step
  lift: boolean // one card lifted out of a strip
  x: number // pointer, canvas units
  y: number
  snap: number // how close a drop must be to a connector, canvas units
  atX: number // where the unit's top-left corner would be put
  atY: number
}

export interface CanvasActions {
  onselect: (step: string, additive: boolean) => void
  onconnect: (from: string, to: string) => void | Promise<unknown>
  /** A Fail port was dragged onto a step (or an arrow from it deleted, target ""): `step` goes on at `target` when it fails. */
  onfail?: (step: string, target: string) => void
  /** An outcome port (success, failure or a named outcome) was dragged onto a step: `to` runs when `from` ends with it. */
  onoutcome?: (from: string, outcome: string, to: string) => void
  /** The + beside an outcome port was clicked: a step is to be added that runs on that outcome of `step`. */
  onaddon?: (step: string, outcome: string, clientX: number, clientY: number) => void
  /** The person switched the outcomes that take the arrow from step `from` to step `to`: its success, its failure, both or neither. */
  onarrow?: (from: string, to: string, outcomes: string[]) => void
  /** The person tried to change the flow (move a step, open a row) while Edit is off. */
  onlocked?: () => void
  oncollapse: (unit: string, collapsed: boolean) => void
  /** A double-click on a request or flow card: open what the step calls. */
  onopen?: (step: string) => void
  onaddcase?: (condition: string) => void // the "+ else if" under a condition (editing only)
  onaddinlane?: (container: string, lane: number, e: MouseEvent) => void // the "+ Add a step" in an empty lane (editing only)
  oncontext?: (step: string, e: MouseEvent) => void // a right-click on a card
  /** A + was clicked: a new step goes right before or after `near.step`; near is null for the + of an empty flow. */
  onadd?: (clientX: number, clientY: number, near: { step: string; before: boolean } | null) => void
  ontoolbar?: (tool: 'add' | 'skip' | 'break' | 'duplicate' | 'delete', step: string, e: MouseEvent) => void // the selected card's toolbar
  oncolour?: (step: string, colour: string) => void
  onarrows?: (step: string, style: string) => void // the selected card's arrows tool: '' for square, 'curved'
  oncase?: (step: string, index: number, e: MouseEvent) => void // a Route's case port label (Edit only)
  onnote?: (step: string, text: string) => void // the selected card's note was typed; '' removes it
  /** What was done to a group (see model.Node.Group): fold it, rename it, colour or note it, take it apart, add a step after it, skip or delete its steps. */
  ongroup?: (op: GroupOp, g: GroupBox, arg: string, e?: MouseEvent) => void
  ondrag: (info: DragInfo) => void
  ondrop: (info: DragInfo) => void
  oncancel: () => void
  onviewchange?: (v: CanvasView) => void
  /** A value wire was dropped from one step onto another (Edit only); where it was released, in client points. */
  ondata?: (from: string, to: string, clientX: number, clientY: number) => void
  /** Asked when a link starts: which steps may it end on? The others are dimmed and the reason shows under the pointer. */
  wireTargets?: (from: string, kind: WireKind) => Promise<WireTarget[]>
  onedgerow?: (role: 'start' | 'end', key: string, e: MouseEvent) => void
  onmoveinput?: (from: number, to: number) => void
  onaddinput?: () => void
  onaddoutput?: () => void
}
