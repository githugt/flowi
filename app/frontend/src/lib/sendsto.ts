// "Sends to": the address a request would go to, with each variable filled in for the selected environment, and the
// popover on a variable. Go renders the pieces (the engine's own resolver) and says where each came from; this holds the
// shapes it sends and the few words and colours the screen adds. Nothing here decides a value.
import { bodyPath, type ChainPlan } from './chain'

export type SendSource = 'text' | 'env' | 'secret' | 'generator' | 'value' | 'missing'

/** One part of the line: literal text, or what one {{placeholder}} gives. A secret's text is the mask. */
export interface SendPiece {
  text: string
  /** The placeholder between the braces; '' for literal text. */
  expr: string
  source: SendSource
}

export interface SendsTo {
  environment: string
  pieces: SendPiece[]
  /** The line as text, for copying: a secret is the mask, a missing value is ⟨name⟩. */
  text: string
  error: string
}

export interface VarRow {
  environment: string
  /** set, inherited, missing, secret or secret-unset. */
  state: string
  value: string
  /** For an inherited value: the environment it comes from. */
  source: string
  current: boolean
}

export type CardKind = 'env' | 'secret' | 'generator' | 'runtime' | 'expression'

export interface VarCard {
  expr: string
  name: string
  kind: CardKind
  environment: string
  /** What the variable is now, in a sentence: Go words it. */
  text: string
  /** A secret in the selected environment: hidden, and set through the vault. */
  secret: boolean
  value: string
  set: boolean
  rows: VarRow[]
  canSet: boolean
  error: string
}

/** Whether any part of the address is a {{variable}}. */
export function hasVariable(s: SendsTo | null): boolean {
  return !!s?.pieces.some((p) => p.expr)
}

/**
 * Whether the address bar has the "resolved address" button: only when there is something to resolve (a variable) or
 * something to say (the address cannot be worked out). A plain URL repeats itself, so it gets no button.
 * Before: a permanent "Sends to" row sat under the bar for these requests, and mostly repeated the URL.
 */
export function addressButtonShown(s: SendsTo | null): boolean {
  return !!s && (hasVariable(s) || !!s.error)
}

/** The state mark on the button: a value is missing or the address fails (missing), the environment asks before writes (warn), or nothing. */
export type AddressMark = '' | 'warn' | 'missing'

/** What the mark says, from the same data the popover shows. A missing value or an error outranks the protected environment. */
export function addressMark(s: SendsTo | null, protectedEnvs: readonly string[]): AddressMark {
  if (!addressButtonShown(s) || !s) return ''
  if (s.error || s.pieces.some((p) => p.source === 'missing')) return 'missing'
  if (s.environment && protectedEnvs.includes(s.environment)) return 'warn'
  return ''
}

/** Whether the selected environment asks before a request that changes data is sent. */
export function isGuarded(s: SendsTo | null, protectedEnvs: readonly string[]): boolean {
  return !!s?.environment && protectedEnvs.includes(s.environment)
}

/** The tooltip and the screen reader's name of the button. */
export const ADDRESS_BUTTON_LABEL = 'Show the address with variables filled in'

/** The sentence added to the button's name for its mark, so the mark is not told by colour alone; '' for none. */
export function addressMarkNote(s: SendsTo | null, mark: AddressMark): string {
  if (mark === 'missing') return s?.error ? 'The address cannot be worked out' : 'A variable has no value'
  if (mark === 'warn') return `${s?.environment} asks before a request that changes data is sent`
  return ''
}

/** The colour of a part of the line, from theme tokens: the same colours the variable chips of the address bar use. */
const TINT: Record<SendSource, { color: string; background: string } | null> = {
  text: null,
  env: { color: 'var(--info)', background: 'var(--info-t)' },
  value: { color: 'var(--info)', background: 'var(--info-t)' },
  secret: { color: 'var(--data)', background: 'var(--data-t)' },
  generator: { color: 'var(--literal)', background: 'color-mix(in srgb, var(--literal) 16%, transparent)' },
  missing: { color: 'var(--fail)', background: 'var(--fail-t)' },
}

/**
 * The inline style of a part's button as a chip (the bar of missing values): the mockup's chip, the colour on a tint of
 * it, a radius of 5 px and a 6 px pad. In the line itself ("Sends to", pieceStyle) a part is its colour and nothing else, as in the
 * mockup, except a missing one, which also has the dashed edge and the tint so it is not told by hue alone.
 */
export function chipStyle(source: SendSource): string {
  const t = TINT[source]
  if (!t) return ''
  const edge = source === 'missing' ? 'border: 1px dashed color-mix(in srgb, var(--fail) 70%, transparent);' : 'border: 1px solid transparent;'
  return `color: ${t.color}; background: ${t.background}; ${edge} border-radius: 5px; padding: 0 6px; font: inherit; line-height: 1.5; min-height: 0;`
}

/** The style of a part in the line itself. */
export function pieceStyle(source: SendSource): string {
  const t = TINT[source]
  if (!t) return ''
  if (source === 'missing') return `color: ${t.color}; background: ${t.background}; border: 1px dashed currentColor; border-radius: var(--r-sm); padding: 0 3px; font: inherit; min-height: 0;`
  return `color: ${t.color}; background: none; border: 1px solid transparent; border-radius: var(--r-sm); padding: 0; font: inherit; min-height: 0;`
}

/** What the part shows: the value, ⟨name⟩ for a missing one. A secret is the mask Go sent. */
export function pieceText(p: SendPiece): string {
  return p.source === 'missing' ? `⟨${p.expr}⟩` : p.text
}

const KIND_WORDS: Record<CardKind, string> = {
  env: 'environment variable',
  secret: 'secret',
  generator: 'generator',
  runtime: 'known when it runs',
  expression: 'expression',
}

/** The word on the chip in the popover's heading. */
export function kindWords(kind: CardKind, set: boolean, secret = kind === 'secret'): string {
  if ((kind === 'env' || kind === 'secret') && !set) return 'no value'
  if (secret) return KIND_WORDS.secret
  return KIND_WORDS[kind]
}

/** The screen reader's name for a part: what it is and that it opens the card. */
export function pieceLabel(p: SendPiece, environment: string): string {
  const where = environment ? ` in ${environment}` : ''
  if (p.source === 'missing') return `${p.expr}: no value${where}. Show where it could come from`
  if (p.source === 'secret') return `${p.expr}: a secret, hidden. Show it in every environment`
  return `${p.expr}: ${p.text || '(empty)'}. Show it in every environment`
}

/** What a table cell of the card says about the variable in one environment; a secret is never more than the mask. */
export function rowText(r: VarRow): string {
  if (r.state === 'set' || r.state === 'inherited') return r.value === '' ? '(empty)' : r.value
  if (r.state === 'secret') return r.value
  return 'not set'
}

/** Where an inherited value comes from, in a few words; '' for the rest. */
export function rowNote(r: VarRow): string {
  return r.state === 'inherited' && r.source ? `from ${r.source}` : ''
}

/** A request that returns something that could fill a missing value, as the chain builder works it out. */
export interface Candidate {
  from: string
  field: string
  /** How sure the link is: wired, confirmed or a suggestion. */
  confidence: 'wired' | 'confirmed' | 'suggested'
}

/**
 * The requests the chain builder offers for a value the request lacks: the sources of its input of that name that are
 * another step's response. Go chose them (the links of the Schemas tab); this only reads the plan. The field is the whole
 * path of the value the flow would send (body.id), not the bare $.id of the schema.
 */
export function candidatesFor(plan: ChainPlan, name: string): Candidate[] {
  const goal = plan.chain.steps.find((s) => s.goal)
  const input = goal?.inputs.find((i) => i.name === name)
  if (!input) return []
  return input.options
    .filter((o) => o.kind === 'step')
    .map((o) => ({ from: o.from, field: bodyPath(o.field), confidence: o.status === 'wired' ? 'wired' : o.status === 'confirmed' ? 'confirmed' : 'suggested' }))
}
