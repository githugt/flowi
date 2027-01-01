// What the Save dialog asks when the collection already has a request that does what the one being saved does: the
// choices, worded, and the one that starts selected. Go decides whether there is a duplicate and what fits best.

export interface SaveDup {
  found: boolean
  /** The title of the request the collection has. */
  request: string
  /** version or scenario, from what differs; "" when it sends the same. */
  proposed: string
  why: string
  /** What replacing what that request sends would change. */
  lines: string[]
}

export interface SaveDupOption {
  value: string
  label: string
  hint: string
}

/** The choices: a request of its own is what Save did before, the others use the request the collection has. */
export function saveDuplicateOptions(request: string): SaveDupOption[] {
  return [
    { value: 'separate', label: 'Save as a request of its own', hint: 'A second request for the same call' },
    { value: 'version', label: `Add it to “${request}” as another version`, hint: 'A version is a complete definition of the request' },
    { value: 'scenario', label: `Add it to “${request}” as a scenario`, hint: 'A scenario is the few things that differ, laid over the request when it is sent' },
    { value: 'overwrite', label: `Replace what “${request}” sends`, hint: 'What you wrote there (notes, variables, sign-in) stays' },
  ]
}

/** The choice that starts selected: what the comparison proposed, else a request of its own, as before. */
export function initialChoice(d: Pick<SaveDup, 'proposed'>): string {
  return d.proposed === 'version' || d.proposed === 'scenario' ? d.proposed : 'separate'
}

/** The sentence at the top of the dialog. */
export function saveDuplicateText(d: Pick<SaveDup, 'request' | 'why'>): string {
  const what = `“${d.request}” in this collection already does this.`
  return d.why ? `${what} What differs: ${d.why}.` : `${what} The two send the same.`
}
