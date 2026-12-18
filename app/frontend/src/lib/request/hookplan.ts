// The Hooks section of a request: what runs around a send, in the order it runs, and where each step was written. It is read from the
// same rows as the response's Hooks tab (view.pipeline), so the two never disagree; this one is the plan, that one is what happened.

export interface PlanRow {
  kind: string
  title: string
  detail: string
  method?: string
  tip?: string
  state: string
  reason?: string
  /** A hook step: where it was declared, the file it is written in (a folder's or the collection's), and what it does in a line. */
  level?: string
  source?: string
  summary?: string
}

export type HookLevel = 'collection' | 'folder' | 'request' | 'version'

export interface PlanStep {
  title: string
  /** What the step is (log, delay, request…), or '' when it is a flow this view does not open. */
  type: string
  level: HookLevel | ''
  state: string
  reason: string
  /** What the step does, in a line; '' when it says nothing the name does not. */
  summary: string
  /** The file a folder's or the collection's step is written in, relative to the collection; '' for the request's own. */
  source: string
  /** Written above this request (a folder or the collection): it can be read here, and changed only in that file. */
  inherited: boolean
}

export interface Plan {
  before: PlanStep[]
  /** The request itself, between the two. */
  request: { method: string; url: string } | null
  message: PlanStep[]
  after: PlanStep[]
  /** The engine's own step after the hooks (schema learning), or null. */
  builtin: PlanRow | null
}

/** What the step is: the word before the first " · " of its detail, or '' when there is none. */
export function typeOf(detail: string): string {
  const at = detail.indexOf(' · ')
  return at < 0 ? '' : detail.slice(0, at)
}

const LEVEL_WORDS: Record<HookLevel, string> = { collection: 'Collection', folder: 'Folder', request: 'This request', version: 'This version' }
const LEVEL_TIPS: Record<HookLevel, string> = {
  collection: 'Written on the collection: it runs for every request in it.',
  folder: 'Written on a folder: it runs for every request in it.',
  request: 'Written on this request, for every version of it.',
  version: 'Written on this version of the request only.',
}

export const levelWord = (l: HookLevel): string => LEVEL_WORDS[l]
export const levelTip = (l: HookLevel): string => LEVEL_TIPS[l]

/** The rows of a request's pipeline sorted into what runs before, the request, what runs after, and the built-in step. */
export function hookPlan(rows: PlanRow[]): Plan {
  const plan: Plan = { before: [], request: null, message: [], after: [], builtin: null }
  let into: PlanStep[] | null = null
  for (const row of rows) {
    if (row.kind === 'section') {
      into = row.title.startsWith('Pre') ? plan.before : row.title.startsWith('Message') ? plan.message : row.title.startsWith('Post') ? plan.after : null
    } else if (row.kind === 'api') {
      plan.request = { method: row.method ?? '', url: row.tip ?? '' }
      into = null
    } else if (row.kind === 'builtin') {
      plan.builtin = row
    } else if (into) {
      const level = (row.level ?? '') as HookLevel | ''
      const summary = row.summary ?? ''
      into.push({
        title: row.title,
        type: typeOf(row.detail),
        level,
        state: row.state,
        reason: row.reason ?? '',
        summary: summary === row.title ? '' : summary,
        source: row.source ?? '',
        inherited: level === 'collection' || level === 'folder',
      })
    }
  }
  return plan
}

/** How many hook steps the plan has (the built-in one is not a hook). */
export function stepCount(plan: Plan): number {
  return plan.before.length + plan.message.length + plan.after.length
}
