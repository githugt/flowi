// What the home page works out from Go's counts: which unused-feature ideas to show, and how to say what kinds of
// request there are.

export interface Idea {
  id: string
  title: string
  why: string
  /** "screen:<name>" opens that screen; new-request, new-flow, new-environment and open-request are window actions. */
  action: string
  label: string
}

export interface Home {
  collections: number
  requests: number
  http: number
  messaging: number
  grpc: number
  datasets: number
  flows: number
  environments: number
  secretVars: number
  schedules: number
  blueprints: number
  overlays: number
  withHooks: number
  tracingOn: boolean
  ideas: Idea[]
}

/** The ideas not dismissed, the first `limit` of them, and how many more are waiting behind those. */
export function visibleIdeas(ideas: Idea[], dismissed: Set<string>, limit: number): { shown: Idea[]; more: number } {
  const open = ideas.filter((i) => !dismissed.has(i.id))
  return { shown: open.slice(0, limit), more: Math.max(0, open.length - limit) }
}

/** How many of the ideas on offer were dismissed, so the page can say there are some to bring back. */
export function hiddenCount(ideas: Idea[], dismissed: Set<string>): number {
  return ideas.filter((i) => dismissed.has(i.id)).length
}

/** "12 HTTP · 2 messaging": the kinds of request there are, skipping the kinds there are none of. */
export function breakdownText(h: Pick<Home, 'http' | 'messaging' | 'grpc' | 'datasets'>): string {
  const parts: [number, string][] = [[h.http, 'HTTP'], [h.messaging, 'messaging'], [h.grpc, 'gRPC'], [h.datasets, 'data']]
  return parts.filter(([n]) => n > 0).map(([n, name]) => `${n} ${name}`).join(' · ')
}

/** A value a schedule's flow reads that its environment lacks. */
export interface MissingValue {
  name: string
  secret: boolean
  /** The environment has the row already and only the value is missing: there is nothing to add, only to type. */
  declared: boolean
}

/** One thing that needs the person, as Go words it. */
export interface NeedsYouItem {
  /** The same while the same thing is wrong, so a dismissal holds until something new happens. */
  id: string
  kind: 'failed' | 'unfinished' | 'missing' | 'no-flow'
  level: 'fail' | 'warn'
  title: string
  detail: string
  /** When the run started, local time ("2026-10-22 03:00"); "" for what is not a run. */
  at: string
  schedule: string
  /** The flow's tree node, "" when none. */
  node: string
  /** The run to open in the run inspector, "" when none. */
  run: string
  env: string
  missing: MissingValue[]
}

/** The items not dismissed, in Go's order (worst first). */
export function visibleNeeds(items: NeedsYouItem[], dismissed: Set<string>): NeedsYouItem[] {
  return items.filter((i) => !dismissed.has(i.id))
}

/** How many items were dismissed and are still true, so the page can say there are some to bring back. */
export function hiddenNeeds(items: NeedsYouItem[], dismissed: Set<string>): number {
  return items.filter((i) => dismissed.has(i.id)).length
}

/** The rows "Set in <environment>…" adds: the values the environment does not have a row for yet. */
export function rowsToAdd(item: Pick<NeedsYouItem, 'missing'>): { name: string; secret: boolean }[] {
  return item.missing.filter((m) => !m.declared).map((m) => ({ name: m.name, secret: m.secret }))
}

/** What the flows did since the person was last here, as Go counts and words it. */
export interface Since {
  /** The moment asked about, local time; "" when none is known. */
  at: string
  /** No run was saved since. */
  quiet: boolean
  chips: { text: string; level: 'fail' | 'warn' | 'ok' | '' }[]
}

/**
 * The nodes whose flow is running, after one more update from Go. Returns the same array when nothing changed, so a run's
 * many updates (each step finishing) do not make the page read its run reports again.
 */
export function runningAfter(running: string[], node: string, isRunning: boolean): string[] {
  const has = running.includes(node)
  if (isRunning === has) return running
  return isRunning ? [...running, node] : running.filter((n) => n !== node)
}

/**
 * Whether the page explains what it reports, because it has nothing to report and no schedule exists: it says what the page
 * would tell the person and how to get that (a call to action). With schedules but nothing to say, nothing is drawn: a quiet
 * page is not announced. False while the report is not read yet, so the box does not flash up first.
 * Before: the sections for schedules were not drawn at all when empty, so a user with no schedules could not tell the page
 * reports back at all.
 */
export function explainsReporting(h: Pick<Home, 'collections' | 'schedules'> | null, needsLoaded: boolean, shownNeeds: number): boolean {
  return !!h && needsLoaded && h.collections > 0 && h.schedules === 0 && shownNeeds === 0
}

/** The page's first word by the hour of the day: "Good morning" until noon, "Good afternoon" until six, then "Good evening". */
export function greeting(now: Date): string {
  const h = now.getHours()
  return h < 12 ? 'Good morning' : h < 18 ? 'Good afternoon' : 'Good evening'
}

/**
 * The line of the notice shown at start-up when the window opened on restored tabs (not on Home) and something needs the
 * person; '' when nothing does. Counts only what was not dismissed.
 */
export function needsNote(items: NeedsYouItem[], dismissed: Set<string>): string {
  const open = visibleNeeds(items, dismissed)
  if (!open.length) return ''
  if (open.length === 1) return `${open[0].title}.`
  return `${open.length} things need you: ${open[0].title}, and ${open.length - 1} more.`
}
