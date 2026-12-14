export interface WelcomeInput {
  collections: string[]
  selectedEnv: string
  environments: number
  firstRequest?: string
  firstFlow?: string
  /** A request was sent or a flow run (the journal is not empty). */
  sent?: boolean
  /** A check was added to a request. */
  checked?: boolean
}

export interface WelcomeStep {
  done: boolean
  title: string
  detail: string
}

/** The model the product is built on, said once on the welcome screen. */
export const MODEL_LINE = 'Request (one call) → Flow (calls in order, passing values along) → Assertion (fails the run when something is off)'

/** The first-run checklist. The last step adds a check: before, the list never mentioned checks at all. */
export function welcomeSteps(i: WelcomeInput): WelcomeStep[] {
  const example = i.firstRequest ? `For example ${i.firstRequest}${i.firstFlow ? ` or the ${i.firstFlow} flow` : ''}.` : 'Once a collection is open.'
  return [
    {
      done: i.collections.length > 0,
      title: 'Open a collection',
      // Before: "Mount a folder of requests and flows" never said what a collection is.
      detail: i.collections.length ? i.collections.join(', ') : 'A collection is a folder of YAML files, ideally in your git repo. Open one, or create a new one.',
    },
    { done: !!i.selectedEnv, title: 'Choose an environment', detail: i.selectedEnv ? `Using ${i.selectedEnv}.` : i.environments ? 'Requests read {{env.…}} values from it.' : 'Create one for values like base_url.' },
    // Before: both were hard-coded not done, so the list could never get past 2 of 4.
    { done: !!i.sent, title: 'Send a request or run a flow', detail: i.sent ? 'Done: see it in the journal on Home.' : example },
    { done: !!i.checked, title: 'Add an assertion', detail: 'Open a request, go to the Assertions tab, add response.status == 200, and send again. A failed assertion fails the run.' },
  ]
}

const CHECK_KEY = 'flowi.welcome.checkAdded'

/** Remembers on this machine that a check was added: the checklist's last step reads it. */
export function markCheckAdded(): void {
  try {
    localStorage.setItem(CHECK_KEY, '1')
  } catch {
    // storage may be blocked: the step then stays open
  }
}

/** Whether a check was ever added in this app. */
export function checkAdded(): boolean {
  try {
    return localStorage.getItem(CHECK_KEY) === '1'
  } catch {
    return false
  }
}
