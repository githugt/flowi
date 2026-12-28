// The chain builder's dialog: "Build a flow that reaches this request". Go works the chain out (collection_chain.go); this
// holds the shapes it sends and the few words and choices the dialog adds. Nothing here decides where a value comes from.
import { plural } from '$lib/format/plural'
import type * as bridge from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models.js'

export type ChainSource = bridge.ChainSource

export type ChainInput = bridge.ChainInput

export type ChainStep = bridge.ChainStep

/** A request offered for a place in the recipe: the check, what causes a message, the rows to run over. */
export interface ChainOption { request: string; node: string; name: string; method: string; chosen: boolean; columns: string[] }

/** What a flow is for. */
export type GoalKind = string // look, change or wait

/** A request a flow can be built to reach. */
export interface ChainGoal { request: string; path: string; node: string; name: string; method: string; kind: GoalKind; group: string }

/** A change Create makes to a request, shown before it is made. */
export interface ChainEdit { request: string; name: string; lines: { before: string; after: string }[]; blocked: string }

/** What sending a request to see what it returns found. */
export interface ChainLook { fields: number; problem: string }

export interface ChainFlowInput { name: string; steps: string[]; default: string }
export interface ChainCleanup { request: string; node: string; method: string; undoes: string; chosen: boolean; reasons: string }

export type ChainRelated = bridge.ChainRelated

export type Chain = bridge.Chain

export type ChainPlan = bridge.ChainPlan

/** A person's choice of where one input comes from; the same shape Go takes. */
export interface ChainPick { request: string; input: string; source: 'step' | 'row' | 'flow' | 'literal'; from: string; field: string; value: string }

export type ChainChoices = bridge.ChainChoices

export type ChainShape = bridge.ChainShape

export const noChoices = (): ChainChoices => ({ picks: [], cleanups: [], extras: [], inputs: {}, name: '', each: '', check: '', trigger: '', shape: '', cover: '', pageIn: '', pageStop: '', pollOn: '', pollIs: '' })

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

/**
 * A response field as the flow reads it from a step's output: body.a.b, body.items[0].id ($.a.b, $.items[].id), or a header,
 * which is how a step's headers are keyed: headers.Location. The same as Go's fieldExpr, so a label names the value that is
 * sent, not half of it.
 */
export function bodyPath(field: string): string {
  if (field.startsWith('header:')) return 'headers.' + field.slice('header:'.length).replace(/(^|-)[a-z]/g, (m) => m.toUpperCase())
  return field.startsWith('$') ? 'body' + field.slice(1).replaceAll('[]', '[0]') : field
}

/** How an option reads in the select: the request and the whole path of the value that supplies it, or what the other kinds mean. */
export function optionLabel(o: ChainSource, input?: Pick<ChainInput, 'typed' | 'token'>): string {
  if (o.kind === 'step') {
    if (o.status === 'unseen') return `${o.name} (not sent yet)`
    const from = `${o.how ? o.name : o.from} → ${bodyPath(o.field)}`
    return o.how === 'make' ? `a new one: ${from}` : from
  }
  if (o.kind === 'row') return `each row’s ${o.field}`
  if (o.kind === 'page') return 'the page it is on'
  if (o.kind === 'flow') return 'a value the flow asks for'
  if (!input?.typed) return 'type a value…'
  return input.token ? 'keep the token typed in' : `keep ${input.typed}`
}

/** Whether a source is a link the API description itself declares (Go says so in the reason). */
const declared = (c: Pick<ChainSource, 'reasons'>): boolean => !!c.reasons?.some((r) => r.includes('API description'))

/** The labels of the groups an input's sources fall into, in the order the select shows them. */
export const SOURCE_GROUPS = ['Each row', 'Declared by the API description', 'Already linked', 'Best guesses', 'Other'] as const
type SourceGroup = (typeof SOURCE_GROUPS)[number]

function sourceGroup(o: ChainSource): SourceGroup {
  if (o.kind === 'row' || o.kind === 'page') return 'Each row'
  if (o.kind !== 'step') return 'Other'
  if (o.status === 'wired' && declared(o)) return 'Declared by the API description'
  if (o.status === 'wired' || o.status === 'confirmed') return 'Already linked'
  return 'Best guesses'
}

/**
 * The sources of an input in groups, facts before guesses and guesses best first (Go orders them), so a long list reads as
 * a few short ones. One group is returned as it is, with no label: a heading over a single group says nothing.
 * Before: every source of an input was one flat list, a wire a flow already makes beside a weak guess.
 */
export function sourceGroups(options: ChainSource[]): { label: string; options: ChainSource[] }[] {
  const out = SOURCE_GROUPS.map((label) => ({ label: label as string, options: options.filter((o) => sourceGroup(o) === label) })).filter((g) => g.options.length > 0)
  return out.length === 1 ? [{ label: '', options: out[0].options }] : out
}

export type ShapeOption = { value: string; label: string; about: string; fit: string }

/** The word beside a shape that fits the collection: "suggested" for the best fit, "likely" for the next, nothing for one that is only possible. */
export const fitWord = (fit: string): string => (fit === 'best' ? 'suggested' : fit === 'likely' ? 'likely' : '')

const fitRank = (fit: string): number => (fit === 'best' ? 0 : fit === 'likely' ? 1 : 2)

/**
 * The ways to run the flow, for one select: "once" is always there and is the start; the shapes Go thinks fit come before
 * it, best first, and the ones that are only possible after it, so the choices read from the likely to the unlikely and a
 * suggestion is never lost under a list. Rows are the shape "each": one option for each request whose rows it could take.
 * Before: the only choice was once or for each row, and a list that comes in pages or a read that must be waited for
 * had no place on the screen.
 */
export function runOptions(chain: Pick<Chain, 'shapes' | 'rows'>): ShapeOption[] {
  const shapes = chain.shapes.filter((s) => s.group === 'run')
  const fit = (id: string): string => shapes.find((s) => s.id === id)?.fit ?? 'possible'
  const all: ShapeOption[] = [
    ...shapes.filter((s) => s.id !== 'each').map((s) => ({ value: s.id, label: s.title, about: s.about, fit: s.fit })),
    ...chain.rows.map((r) => ({ value: 'each:' + r.request, label: `Once for each row of ${r.name}`, about: shapes.find((s) => s.id === 'each')?.about ?? '', fit: fit('each') })),
  ]
  const before = all.filter((o) => fitRank(o.fit) < 2).sort((a, b) => fitRank(a.fit) - fitRank(b.fit))
  const after = all.filter((o) => fitRank(o.fit) >= 2)
  return [...before, { value: '', label: 'Once', about: 'Send the requests once, in order.', fit: '' }, ...after]
}

/** The run option the flow has now: the chosen shape, a request whose rows it runs over, or once. */
export const runValue = (chain: Pick<Chain, 'shapes' | 'each'>): string => (chain.each ? 'each:' + chain.each : (chain.shapes.find((s) => s.group === 'run' && s.chosen && s.id !== 'each')?.id ?? ''))

/** What goes around the request, in one select the same way: on its own, then the covers that fit, best first. */
export function coverOptions(chain: Pick<Chain, 'shapes'>): ShapeOption[] {
  const covers = chain.shapes.filter((s) => s.group === 'cover').map((s) => ({ value: s.id, label: s.title, about: s.about, fit: s.fit })).sort((a, b) => fitRank(a.fit) - fitRank(b.fit))
  const before = covers.filter((o) => fitRank(o.fit) < 2)
  const after = covers.filter((o) => fitRank(o.fit) >= 2)
  return [...before, { value: '', label: 'On its own', about: 'Only what the request needs, with the check and cleanup below.', fit: '' }, ...after]
}

export const coverValue = (chain: Pick<Chain, 'shapes'>): string => chain.shapes.find((s) => s.group === 'cover' && s.chosen)?.id ?? ''

/** The option's text in the select: its label, and "suggested" or "likely" after it when the collection points to it. */
export const shapeLabel = (o: ShapeOption): string => (fitWord(o.fit) ? `${o.label} (${fitWord(o.fit)})` : o.label)

export type ChainTone = '' | 'ok' | 'info' | 'warn'

/** The chip beside an input: how sure the chain is of where its value comes from. */
/**
 * Why Flowi thinks a value comes from where it is chosen to come from, in a line: how sure ("strong", "likely", "weak") and
 * the reasons. "" for a source that is not a guess from the evidence (a wire a flow already has, a typed value).
 * Before: the reasons were in a tooltip on the chip, and nobody saw them.
 */
export function evidenceLine(i: Pick<ChainInput, 'chosen'>): string {
  const c = i.chosen
  if (c.kind !== 'step' || !c.reasons?.length) return ''
  return c.band ? `${c.band}: ${c.reasons.join('; ')}` : c.reasons.join('; ')
}

export function inputChip(i: ChainInput): { text: string; tone: ChainTone; title: string } {
  const c = i.chosen
  if (i.choose && c.status === 'unseen') return { text: 'not seen yet', tone: 'warn', title: `Send ${c.name} once so Flowi can see which field holds it` }
  if (i.choose) return { text: 'choose one', tone: 'warn', title: i.state === 'disagree' ? 'Flows feed this from different places' : 'Several sources fit about as well; Flowi does not pick for you' }
  if (c.kind === 'step' && c.status === 'wired' && declared(c)) return { text: 'declared', tone: 'ok', title: 'The API description declares this link between the two requests' }
  if (c.kind === 'step' && c.status === 'wired') return { text: 'a flow feeds it', tone: 'ok', title: 'A flow in this collection already feeds this input from here' }
  if (c.kind === 'step' && c.status === 'confirmed') return { text: 'confirmed', tone: 'ok', title: 'You confirmed this link on the Schemas tab' }
  if (c.kind === 'step' && c.status === 'seen') return { text: 'seen', tone: 'ok', title: 'A response from here held the very value that is typed in' }
  if (c.kind === 'step' && c.status === 'assumed') return { text: 'assumed', tone: 'info', title: 'Not sent yet: this is where such a response usually holds it. Try it to check.' }
  if (c.kind === 'step') return { text: 'suggested', tone: 'info', title: 'A guess from names and shapes: ' + c.reasons.join('; ') }
  if (c.kind === 'page') return { text: 'per page', tone: 'info', title: 'Each page the loop asks for takes its own number, cursor or offset' }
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
  if (m) return { name: i.name, step: m[1], path: m[2] }
  // A Location header is cut to its end: last(split(nodes.create.headers.Location, "/")).
  const h = /^last\(split\(nodes\.([^.[]+)\.(.*?), "\/"\)\)$/.exec(inner)
  return h ? { name: i.name, step: h[1], path: `${h[2]} (its end)` } : { name: i.name, step: '', path: inner }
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

export type ChainTryStep = bridge.ChainTryStep

export type ChainTry = bridge.ChainTry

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
  return JSON.stringify([c.picks, c.cleanups, c.extras, c.inputs, c.each, c.check, c.trigger, c.shape, c.cover, c.pageIn, c.pageStop, c.pollOn, c.pollIs])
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
