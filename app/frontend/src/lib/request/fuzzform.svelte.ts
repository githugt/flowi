// What is typed in a request's Fuzz tab, kept by request: a tab switch remounts the editor, and the places chosen, the
// values written and the last answers should still be there on the way back.
import type { FuzzPlan, FuzzResult } from '$lib/app/types'
import { FUZZ_DEFAULT, FUZZ_EXPECTS, type PlaceRow } from './fuzz'

export class FuzzForm {
  /** At most this many bad bodies in all, as typed. */
  count = $state(String(FUZZ_DEFAULT))
  expect = $state<string>(FUZZ_EXPECTS[0].value)
  rows = $state<PlaceRow[]>([])
  /** What a send would do, as Go last said. */
  plan = $state.raw<FuzzPlan | null>(null)
  planning = $state(false)
  result = $state.raw<FuzzResult | null>(null)
  running = $state(false)
  problem = $state('')
}

const forms = new Map<string, FuzzForm>()

/** The form of a request's Fuzz tab (made on first use). A closed tab's form is kept: it is small. */
export function fuzzForm(node: string): FuzzForm {
  let f = forms.get(node)
  if (!f) {
    f = new FuzzForm()
    forms.set(node, f)
  }
  return f
}
