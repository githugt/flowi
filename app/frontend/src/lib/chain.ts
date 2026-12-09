// The chain builder's dialog: "Build a flow that reaches this request". Go works the chain out (collection_chain.go); this
// holds the shapes it sends and the few words and choices the dialog adds. Nothing here decides where a value comes from.
import { plural } from './plural'

/** One place an input of a step can take its value from. */
export interface ChainSource {
  key: string
  kind: '' | 'step' | 'row' | 'flow' | 'literal'
  from: string
  node: string
  field: string
  status: string
  band: string
  reasons: string[]
  /** The request's name, for a step or a row source. */
  name: string
  /** What a step source does for the value: make, find or sign. */
  how: string
}

export interface ChainInput {
  name: string
  where: string[]
  state: string
  options: ChainSource[]
  chosen: ChainSource
  choose: boolean
  guess: boolean
  value: string
  expr: string
  /** The value typed into the request ("" for one read by name); a token arrives masked. */
  typed: string
  token: boolean
  /** Requests that could supply it once they have been sent. */
  unseen: ChainOption[]
}

export interface ChainStep {
  id: string
  request: string
  node: string
  name: string
  method: string
  writes: string
  goal: boolean
  /** A related request the person added to run before the goal. */
  extra: boolean
  cleanup: boolean
  undoes: string
  inputs: ChainInput[]
  /** What the step is for: "Sign in", "Find an order", "Check it". */
  role: string
  /** It runs once for each row. */
  loop: boolean
  /** It only starts listening; a later step waits on the same connection. */
  listen: boolean
  over: string
}

/** A request offered for a place in the recipe: the check, what causes a message, the rows to run over. */
export interface ChainOption { request: string; node: string; name: string; method: string; chosen: boolean; columns: string[] }

/** What a flow is for. */
export type GoalKind = 'look' | 'change' | 'wait'

/** A request a flow can be built to reach. */
export interface ChainGoal { request: string; path: string; node: string; name: string; method: string; kind: GoalKind; group: string }

/** A change Create makes to a request, shown before it is made. */
export interface ChainEdit { request: string; name: string; lines: { before: string; after: string }[]; blocked: string }

/** What sending a request to see what it returns found. */
export interface ChainLook { fields: number; problem: string }

export interface ChainFlowInput { name: string; steps: string[]; default: string }
export interface ChainCleanup { request: string; node: string; method: string; undoes: string; chosen: boolean; reasons: string }

/** A request whose name says it belongs with the goal, offered as a step to run before it (no variable links them). */
export interface ChainRelated {
  request: string
  node: string
  name: string
  method: string
  /** create, read or update: what its name says it does to the resource. */
  role: string
  score: number
  /** "same resource: order". */
  reason: string
  chosen: boolean
  writes: boolean
}

export interface Chain {
  goal: string
  steps: ChainStep[]
  flowInputs: ChainFlowInput[]
  cleanups: ChainCleanup[]
  related: ChainRelated[]
  writes: string[]
  guesses: number
  choices: number
  notes: string[]
  kind: GoalKind
  checks: ChainOption[]
  triggers: ChainOption[]
  rows: ChainOption[]
  /** The request whose rows the chain runs once for, "" for a single run. */
  each: string
}

export interface ChainPlan {
  chain: Chain
  collection: string
  collectionName: string
  environment: string
  name: string
  file: string
  source: string
  problems: string[]
  blocked: string
  edits: ChainEdit[]
}

/** A person's choice of where one input comes from; the same shape Go takes. */
export interface ChainPick { request: string; input: string; source: 'step' | 'row' | 'flow' | 'literal'; from: string; field: string; value: string }

/** What the dialog sends with every ask: the plan is worked out again from it. */
export interface ChainChoices {
  picks: ChainPick[]
  cleanups: string[]
  extras: string[]
  inputs: Record<string, string>
  name: string
  /** Run once for each row of this request; "" for a single run. */
  each: string
  /** What checks a change: a request, "none", or "" for the builder's pick. */
  check: string
  /** What causes what is waited for, in the same way. */
  trigger: string
}

export const noChoices = (): ChainChoices => ({ picks: [], cleanups: [], extras: [], inputs: {}, name: '', each: '', check: '', trigger: '' })

/** The three things a flow can be for, in the order the dialog shows them. */
export const goalKinds: { id: GoalKind; title: string; about: string }[] = [
  { id: 'look', title: 'Read', about: 'Fetch, and leave things as they are' },
  { id: 'change', title: 'Write', about: 'Create, update, remove or send' },
  { id: 'wait', title: 'Listen', about: 'A message that arrives' },
]

/** The requests of one kind, grouped by the thing they are about, in the collection's order. */
export function groupGoals(goals: ChainGoal[], kind: GoalKind): { group: string; goals: ChainGoal[] }[] {
  const out: { group: string; goals: ChainGoal[] }[] = []
  for (const g of goals) {
    if (g.kind !== kind) continue
    const at = out.find((x) => x.group === g.group)
    if (at) at.goals.push(g)
    else out.push({ group: g.group, goals: [g] })
  }
  return out
}

/** The key a pick is kept under: one per input of one request. */
export const pickId = (request: string, input: string): string => `${request}\n${input}`

/** The value of an option in the select: its key from Go, or "" while the input waits for a choice. */
export const optionValue = (i: ChainInput): string => i.chosen.key

/** What choosing an option of the select means: the pick to keep. `value` is the typed value, for a typed one. */
export function pickOf(request: string, input: ChainInput, key: string, value = ''): ChainPick | null {
  const o = input.options.find((x) => x.key === key)
  if (!o) return null
  if (o.kind === 'step') return { request, input: input.name, source: 'step', from: o.from, field: o.field, value: '' }
  if (o.kind === 'row') return { request, input: input.name, source: 'row', from: o.from, field: o.field, value: '' }
  if (o.kind === 'flow') return { request, input: input.name, source: 'flow', from: '', field: '', value: '' }
  return { request, input: input.name, source: 'literal', from: '', field: '', value }
}

/** A response body field ($.a.b, or $.items[].id for a list) as the flow reads it from a step's output: body.a.b, body.items[0].id. The same as Go's bodyExpr, so a label names the value that is sent, not half of it. */
export const bodyPath = (field: string): string => (field.startsWith('$') ? 'body' + field.slice(1).replaceAll('[]', '[0]') : field)

/** How an option reads in the select: the request and the whole path of the value that supplies it, or what the other kinds mean. */
export function optionLabel(o: ChainSource, input?: Pick<ChainInput, 'typed' | 'token'>): string {
  if (o.kind === 'step') {
    if (o.status === 'unseen') return `${o.name} (not sent yet)`
    const from = `${o.how ? o.name : o.from} → ${bodyPath(o.field)}`
    return o.how === 'make' ? `a new one: ${from}` : from
  }
  if (o.kind === 'row') return `each row’s ${o.field}`
  if (o.kind === 'flow') return 'a value the flow asks for'
  if (!input?.typed) return 'type a value…'
  return input.token ? 'keep the token typed in' : `keep ${input.typed}`
}

export type ChainTone = '' | 'ok' | 'info' | 'warn'

/** The chip beside an input: how sure the chain is of where its value comes from. */
export function inputChip(i: ChainInput): { text: string; tone: ChainTone; title: string } {
  const c = i.chosen
  if (i.choose && c.status === 'unseen') return { text: 'not seen yet', tone: 'warn', title: `Send ${c.name} once so Flowi can see which field holds it` }
  if (i.choose) return { text: 'choose one', tone: 'warn', title: i.state === 'disagree' ? 'Flows feed this from different places' : 'Several sources fit about as well; Flowi does not pick for you' }
  if (c.kind === 'step' && c.status === 'wired') return { text: 'a flow feeds it', tone: 'ok', title: 'A flow in this collection already feeds this input from here' }
  if (c.kind === 'step' && c.status === 'confirmed') return { text: 'confirmed', tone: 'ok', title: 'You confirmed this link on the Schemas tab' }
  if (c.kind === 'step' && c.status === 'seen') return { text: 'seen', tone: 'ok', title: 'A response from here held the very value that is typed in' }
  if (c.kind === 'step' && c.status === 'assumed') return { text: 'assumed', tone: 'info', title: 'Not sent yet: this is where such a response usually holds it. Try it to check.' }
  if (c.kind === 'step') return { text: 'suggested', tone: 'info', title: 'A guess from names and shapes: ' + c.reasons.join('; ') }
  if (c.kind === 'row') return { text: 'per row', tone: 'info', title: 'Each run of the steps takes it from the row it is on' }
  if (c.kind === 'flow') return { text: i.typed ? 'asked at run' : 'needs a value', tone: i.typed ? '' : 'warn', title: i.typed ? 'The flow asks for it, and starts with the value typed in' : 'Nothing supplies this, so the flow asks for it' }
  if (c.kind === 'literal' && i.typed) return { text: 'as typed', tone: '', title: 'The request is sent as it is written' }
  if (c.kind === 'literal') return { text: 'typed', tone: '', title: 'A value you typed; it is written into the flow as it is' }
  return { text: '', tone: '', title: '' }
}

/** A wire of the draft in its parts: the input, the step the value comes from ("" for a flow input or a typed value) and the whole path read from it. */
export function wireParts(i: ChainInput): { name: string; step: string; path: string } {
  const inner = i.expr.replace(/^\{\{|\}\}$/g, '')
  if (!inner) return { name: i.name, step: '', path: '(choose a source)' }
  const m = /^nodes\.([^.[]+)\.(.*)$/.exec(inner)
  return m ? { name: i.name, step: m[1], path: m[2] } : { name: i.name, step: '', path: inner }
}

/** The same thing as a line, for the draft's wires: "order_id ← create.body.id". */
export function wireText(i: ChainInput): string {
  const w = wireParts(i)
  return `${w.name} ← ${w.step ? `${w.step}.` : ''}${w.path}`
}

/** What the draft adds up to: steps, wires from earlier steps, and how many of those wires are guesses. */
export function chainSummary(c: Chain): string {
  const wires = c.steps.reduce((n, s) => n + s.inputs.filter((i) => i.chosen.kind === 'step' || i.chosen.kind === 'row').length, 0)
  const parts = [plural(c.steps.length, 'step'), plural(wires, 'wire')]
  if (c.guesses) parts.push(`${c.guesses} from ${c.guesses === 1 ? 'a guess' : 'guesses'}`)
  if (c.choices) parts.push(`${c.choices} to choose`)
  return parts.join(' · ')
}

/** The steps that change data, named with how: "login (POST), create (POST)". "" when every step is a read. */
export function writesText(c: Chain): string {
  return c.steps
    .filter((s) => s.writes)
    .map((s) => `${s.id} (${s.writes})`)
    .join(', ')
}

/** The warning above the steps: what running the flow does to the server, and where. */
export function writesNote(c: Chain, environment: string): string {
  const named = writesText(c)
  if (!named) return ''
  const where = environment ? `on ${environment}` : 'on the server the environment names'
  return `Sending this flow changes data ${where}, every time it runs: ${named}.`
}

/** The cleanup offer's line: what it removes and why Flowi thinks it fits. */
export function cleanupText(c: ChainCleanup): string {
  const why = c.reasons ? ` ${c.reasons[0].toUpperCase()}${c.reasons.slice(1)}.` : ''
  return `Add ${c.request} as the last step, to undo what ${c.undoes} makes.${why}`
}

/** Whether something can be created: nothing blocks it and nothing is waiting for a choice. */
export const canCreate = (p: ChainPlan | null): boolean => !!p && !p.blocked && p.chain.steps.length > 0

// "Try on staging": the draft chain is sent for real and each step reports back. Go decides what a step's status, its
// values and "where it stopped" are (collection_chain_try.go); this holds the shapes and the few words the dialog adds.

/** The value one input of a step took from the run. A masked value is hidden: a credential, or a secret the run knows. */
export interface ChainTryValue { input: string; from: string; value: string; masked: boolean; seen: boolean }

export interface ChainTryStep {
  id: string
  request: string
  name: string
  status: '' | 'running' | 'passed' | 'failed' | 'error' | 'skipped' | 'cancelled'
  millis: number
  sent: string
  http: number
  problem: string
  code: string
  values: ChainTryValue[]
  writes: string
  cleanup: boolean
}

export interface ChainTry {
  key: string
  environment: string
  status: string
  millis: number
  steps: ChainTryStep[]
  stopped: string
  note: string
}

/**
 * Whether a try left data behind that the chain's cleanup step would undo, and the run stopped before it: a step that
 * changes data passed, a cleanup step was added and did not run (skipped after the failure, or never reached). A try that went all the way has run its cleanup.
 * Before: the dialog said "the cleanup step did not run, so nothing was undone" and left it at that.
 */
export function canCleanUp(a: ChainTry | null | undefined): boolean {
  if (!a || a.status === 'passed') return false
  const wrote = a.steps.some((s) => !s.cleanup && s.writes !== '' && s.status === 'passed')
  return wrote && a.steps.some((s) => s.cleanup && (s.status === '' || s.status === 'skipped'))
}

/** The "chaintry" event: one step that started or ended. It never carries a value. */
export interface ChainTryProgress { key: string; id: string; status: ChainTryStep['status']; millis: number }

/** What Go keys a try by: one try runs per request at a time. */
export const tryKey = (collection: string, request: string): string => `chain:${collection}:${request}`

/** What a try depends on: a change to any of these makes its answer stale. The flow's name does not matter to it. */
export function trySignature(c: ChainChoices): string {
  return JSON.stringify([c.picks, c.cleanups, c.extras, c.inputs, c.each, c.check, c.trigger])
}

/** A duration for a step: "70 ms", "1.2 s". */
export function millisText(ms: number): string {
  return ms < 1000 ? `${Math.round(ms)} ms` : `${(ms / 1000).toFixed(1)} s`
}

/** The dot beside a step's result: green passed, red failed, blue while it runs, plain when it was not reached. */
export function tryTone(status: ChainTryStep['status']): '' | 'ok' | 'bad' | 'info' {
  switch (status) {
    case 'passed':
      return 'ok'
    case 'failed':
    case 'error':
      return 'bad'
    case 'running':
      return 'info'
    default:
      return ''
  }
}

/** A step's result in words: "passed · 201 · 70 ms", "running", "failed · 402 · 60 ms", "not reached". */
export function tryStatusText(s: Pick<ChainTryStep, 'status' | 'http' | 'millis'>): string {
  switch (s.status) {
    case '':
      return 'not reached'
    case 'running':
      return 'running'
    case 'skipped':
      return 'did not run'
    case 'cancelled':
      return 'cancelled'
  }
  const parts: string[] = [s.status]
  if (s.http) parts.push(String(s.http))
  if (s.millis) parts.push(millisText(s.millis))
  return parts.join(' · ')
}

/** What a value reads as beside its input: the value, a hidden one as dots, and "not seen" when the run never got it. */
export const tryValueText = (v: ChainTryValue): string => (v.seen ? v.value : 'not seen')

/** Whether the draft can be tried: it has steps and nothing waits for a choice. A name that is taken only stops Create. */
export const canTry = (p: ChainPlan | null): boolean => !!p && p.chain.choices === 0 && p.chain.steps.length > 0

/** A step as the progress event shows it while the run is still going: its status and time, and nothing else yet. */
export const progressStep = (p: ChainTryProgress): ChainTryStep => ({ id: p.id, request: '', name: '', status: p.status, millis: p.millis, sent: '', http: 0, problem: '', code: '', values: [], writes: '', cleanup: false })

/** What a related request's role says about where it goes: a create makes the thing first, a read looks at it, an update changes it. */
export function relatedRole(role: string): string {
  return role === 'create' ? 'creates it' : role === 'update' ? 'changes it' : 'reads it'
}

/** The line above the suggestions: what they are and why they are offered. */
export function relatedLede(goalName: string, count: number): string {
  return count === 0
    ? `No other request is named like ${goalName}.`
    : `Requests named like ${goalName}. Add one to send it first: nothing links them by a value, only their names do.`
}
