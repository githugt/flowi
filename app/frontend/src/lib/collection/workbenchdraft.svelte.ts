// The Workbench as the person last left it, so going to another tab and back keeps the picked responses, the builder's
// choices, the statement and the answer. Closing the Workbench tab forgets it. Switching workspaces restarts Flowi.
// Before: going to a request to check a field name and coming back started the question over.
import type { WorkbenchAnswer } from '$lib/app/types'
import { emptyQuestion, type Picked } from './workbench'

export const WORKBENCH_NODE = 'screen:workbench'

const fresh = () => ({
  screen: 'builder' as 'builder' | 'custom',
  picked: [] as Picked[],
  question: emptyQuestion(),
  built: null as WorkbenchAnswer | null,
  /** "" until picked: the chart for an answer that sums something up, else the table. */
  builtShown: '' as '' | 'table' | 'chart',
  /** What the response lists are narrowed to: "recent", a collection's id, or "" for all. */
  from: 'recent',
  /** The typed statement says something the builder's blocks cannot, so they are not it. */
  unread: false,
  mode: 'sql' as 'sql' | 'path',
  statement: '',
  /** The statement Custom was last given, so one nobody has edited can be replaced. */
  given: '',
  answer: null as WorkbenchAnswer | null,
  answerShown: 'table' as 'table' | 'chart',
})

export const workbenchDraft = $state(fresh())

/** How many times each has been asked for: only the answer to the last one is kept, even across a tab switch. */
export const workbenchTurns = { build: 0, ask: 0 }

export function forgetWorkbench() {
  workbenchTurns.build++
  workbenchTurns.ask++
  Object.assign(workbenchDraft, fresh())
}
