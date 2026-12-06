// The Changes screen of a collection: what differs from the last git commit, in the window's words. Go reviews
// (lib/changes); this is how the screen and the footer name what came back.
import { plural } from './plural'

/** The node of a collection's Changes tab: screen:changes:<id>, one tab for each collection. */
export const CHANGES_PREFIX = 'screen:changes:'

export const changesNode = (collection: string): string => CHANGES_PREFIX + collection

/** The collection a Changes tab belongs to; '' for any other node. */
export const changesCollection = (node: string): string => (node.startsWith(CHANGES_PREFIX) ? node.slice(CHANGES_PREFIX.length) : '')

export interface ReviewChange {
  section: string
  version: string
  label: string
  before: string
  after: string
  detail: string
}

export interface ReviewUser {
  kind: string
  name: string
  step: string
  node: string
}

export interface ReviewImpact {
  /** breaks, changes or info. */
  level: string
  text: string
  users: ReviewUser[]
}

export interface ReviewFinding {
  /** high or medium. */
  level: string
  where: string
  why: string
  hint: string
  /** "Move to secrets" can act on it: a header, query parameter, form field or variable of a request. */
  movable: boolean
  name: string
  version: string
  list: string
  /** The name the secret would get. */
  secret: string
}

export interface ReviewItem {
  /** The item's id: the request a "Move to secrets" names. */
  id: string
  kind: string
  kindLabel: string
  /** added, modified, deleted or renamed. */
  state: string
  stateLabel: string
  name: string
  file: string
  oldFile: string
  node: string
  summary: string
  formatOnly: boolean
  problem: string
  changes: ReviewChange[]
  impact: ReviewImpact[]
  secrets: ReviewFinding[]
}

export interface ReviewGate {
  /** ok, fail or info. */
  level: string
  title: string
  detail: string
}

export interface Review {
  /** ok, not-repository, no-git or failed. */
  state: string
  message: string
  collection: string
  headline: string
  unborn: boolean
  gates: ReviewGate[]
  items: ReviewItem[]
}

export interface ReviewBrief {
  state: string
  changed: number
  secrets: number
  breaks: number
}

/** What the footer chip says: how many items differ, and the worst thing in them. '' when there is nothing to say. */
export function changesChip(b: ReviewBrief | undefined): { text: string; tone: 'fail' | 'warn' | 'info'; title: string } | undefined {
  if (!b || b.state !== 'ok' || b.changed === 0) return undefined
  const text = `${b.changed} changed`
  if (b.secrets > 0) return { text, tone: 'fail', title: `${plural(b.changed, 'item')} differ from the last commit, and ${plural(b.secrets, 'possible credential')} would be committed with them. Open the review.` }
  if (b.breaks > 0) return { text, tone: 'warn', title: `${plural(b.changed, 'item')} differ from the last commit, and ${b.breaks === 1 ? 'one thing' : `${b.breaks} things`} that works today would break. Open the review.` }
  return { text, tone: 'info', title: `${plural(b.changed, 'item')} differ from the last commit. Open the review.` }
}

/** The tone an impact line wears. */
export function impactTone(level: string): 'fail' | 'warn' | 'info' {
  return level === 'breaks' ? 'fail' : level === 'changes' ? 'warn' : 'info'
}

/** The word on an impact line's badge. */
export function impactWord(level: string): string {
  return level === 'breaks' ? 'Breaks' : level === 'changes' ? 'Changes' : 'Note'
}

/** The tone and word of a finding. */
export function findingTone(level: string): 'fail' | 'warn' {
  return level === 'high' ? 'fail' : 'warn'
}

export function findingWord(level: string): string {
  return level === 'high' ? 'Likely a credential' : 'May be a credential'
}

/** The item's worst problem, to draw it first and open it: a break or a credential, then an unreadable file. */
export function itemSeverity(it: ReviewItem): 0 | 1 | 2 {
  if (it.secrets.length > 0 || it.impact.some((i) => i.level === 'breaks')) return 2
  if (it.problem) return 2
  if (it.impact.some((i) => i.level === 'changes')) return 1
  return 0
}

/** Before and after of a change, as the lines of a diff: what was is a deleted line, what is now an added one. */
export function changeLines(c: ReviewChange): { kind: 'add' | 'del'; text: string }[] {
  const out: { kind: 'add' | 'del'; text: string }[] = []
  if (c.before) for (const t of c.before.split('\n')) out.push({ kind: 'del', text: t })
  if (c.after) for (const t of c.after.split('\n')) out.push({ kind: 'add', text: t })
  return out
}

/** The label of an item's header: "orders/create" under its kind, and a moved file's old place. */
export function itemPlace(it: ReviewItem): string {
  return it.oldFile && it.oldFile !== it.file ? `${it.oldFile} to ${it.file}` : it.file
}

/** Why "Move to secrets" is not offered for a finding, or '' when it is (it is a row of a request and an environment is chosen). */
export function moveBlocked(f: Pick<ReviewFinding, 'movable'>, env: string): string {
  if (!f.movable) return 'Only a header, a query parameter, a form field or a variable of a request can be moved in one step. Edit this one by hand.'
  if (!env) return 'Choose an environment first: the secret is kept for it.'
  return ''
}

/** What the confirmation says before a value is moved: what is written where, and what is not touched. */
export function moveQuestion(f: Pick<ReviewFinding, 'name' | 'secret' | 'where'>, env: string): { title: string; text: string } {
  return {
    title: `Move ${f.name} to the secrets?`,
    text:
      `The value is stored in your vault as the secret ${f.secret} for the ${env} environment, and the request is changed to read {{secret.${f.secret}}} where the value was (${f.where}). ` +
      `The environment file gains the declaration, never the value. Nothing is staged, committed or reverted: the review shows the change like any other.`,
  }
}
