// What the Record tool says and decides, apart from how it looks. The view comes from Go (RecorderView); the words and
// the small decisions about it are here so a test can read them.
import type { RecIgnored, RecRequest, RecRule, RecorderForm, RecorderView } from '$lib/app/types'

/** The address a client calls: the recorder listens on a loopback address, a client reaches it as localhost. */
export function proxyUrl(addr: string): string {
  const port = addr.slice(addr.lastIndexOf(':') + 1)
  return `http://localhost:${port || '8787'}`
}

/** Why Start cannot be pressed yet, in words; empty when it can. */
export function notReady(f: Pick<RecorderForm, 'upstream' | 'place'>): string {
  const u = f.upstream.trim()
  if (!u) return 'Say which API the recorder passes calls on to.'
  if (!/^https?:\/\/[^/\s]+/i.test(u)) return 'The API must be an address starting with http:// or https://.'
  if (!f.place) return 'Choose where the requests are saved.'
  return ''
}

export type RuleKind = 'method' | 'path' | 'status' | 'type'
export type RuleOp = 'is' | 'isnot' | 'in' | 'notin' | 'starts' | 'notstarts' | 'ends' | 'notends' | 'contains' | 'notcontains' | 'matches' | 'notmatches'

/** The comparisons of the things with a few fixed values: each has its opposite, and a list written with commas. */
const listedOps: { op: RuleOp; label: string }[] = [
  { op: 'is', label: 'is' },
  { op: 'isnot', label: 'is not' },
  { op: 'in', label: 'includes' },
  { op: 'notin', label: 'does not include' },
]

/** What a rule can be about, and how it compares: each rule looks at one thing, so a word in a body never ignores a call. */
export const ruleKinds: { kind: RuleKind; label: string; ops: { op: RuleOp; label: string }[]; hint: string }[] = [
  { kind: 'method', label: 'Method', ops: listedOps, hint: 'GET, POST, OPTIONS…' },
  {
    kind: 'path',
    label: 'Path',
    ops: [
      { op: 'starts', label: 'starts with' },
      { op: 'notstarts', label: 'does not start with' },
      { op: 'contains', label: 'contains' },
      { op: 'notcontains', label: 'does not contain' },
      { op: 'ends', label: 'ends with' },
      { op: 'notends', label: 'does not end with' },
      { op: 'matches', label: 'matches' },
      { op: 'notmatches', label: 'does not match' },
      { op: 'is', label: 'is' },
      { op: 'isnot', label: 'is not' },
    ],
    hint: '/health  (matches takes * for any text: /v*/ping)',
  },
  { kind: 'status', label: 'Status', ops: listedOps, hint: '304, or 3xx for a whole group' },
  { kind: 'type', label: 'Response type', ops: listedOps, hint: 'image, style, script or font' },
]

/** What to write for a comparison: a list is written with commas, and its example says so. */
export function valueHint(kind: RuleKind, op: RuleOp): string {
  if (op !== 'in' && op !== 'notin') return ruleKinds.find((x) => x.kind === kind)!.hint
  const example = { method: 'GET, HEAD', status: '304, 5xx', type: 'image, font', path: '' }[kind]
  return `${example}  (separate them with commas)`
}

/** Whether the value is picked from the answer types rather than typed: one type at a time. */
export const picksType = (d: RuleDraft) => d.kind === 'type' && (d.op === 'is' || d.op === 'isnot')

/** The draft with a comparison chosen; a picked type that a list had made into text goes back to a type that exists. */
export function withOp(d: RuleDraft, op: RuleOp): RuleDraft {
  const next = { ...d, op }
  return picksType(next) && !typeClasses.includes(next.value) ? { ...next, value: typeClasses[0] } : next
}

export const typeClasses = ['image', 'style', 'script', 'font']

export interface RuleDraft { kind: RuleKind; op: RuleOp; value: string }

export const emptyDraft = (): RuleDraft => ({ kind: 'path', op: 'starts', value: '' })

/** The draft with a kind chosen: the comparison is one that kind has, kept when it can be. */
export function withKind(d: RuleDraft, kind: RuleKind): RuleDraft {
  const k = ruleKinds.find((x) => x.kind === kind)!
  // A path coming from another kind starts at "starts with", its usual one, not at the "is" the others share.
  const keep = d.kind === kind || kind !== 'path'
  return { kind, op: keep && k.ops.some((o) => o.op === d.op) ? d.op : k.ops[0].op, value: kind === 'type' ? typeClasses[0] : d.kind === kind ? d.value : '' }
}

/** The rule a draft makes; empty value is not a rule. */
export function draftToRule(d: RuleDraft): RecRule | null {
  const value = d.value.trim()
  if (!value) return null
  return { id: '', label: '', builtin: '', kind: d.kind, op: d.op, value: d.kind === 'method' ? value.toUpperCase() : value, off: false }
}

/** The line under the rule's panel: what it would do to the calls so far. */
export function previewLine(p: { matching: number; total: number; error?: string }): string {
  if (p.error) return p.error
  if (p.total === 0) return 'No calls yet to try it on.'
  if (p.matching === 0) return `Would ignore none of the ${p.total} calls so far.`
  return `Would ignore ${p.matching} of the ${p.total} call${p.total === 1 ? '' : 's'} so far.`
}

/** A rule's chip: its words, and whether it is on. */
export const ruleOn = (r: RecRule) => !r.off

/** The words under a name that was not typed by the person; empty for their own. */
export function nameSource(r: Pick<RecRequest, 'nameFrom'>): string {
  switch (r.nameFrom) {
    case 'description': return 'API description'
    case 'rule':
    case 'path': return 'guessed'
    default: return ''
  }
}

/** The line at the top of the window while a recording runs. */
export function barText(v: Pick<RecorderView, 'state' | 'paused' | 'counts' | 'addr'>): string {
  const n = v.counts
  const where = v.addr ? ` on ${proxyUrl(v.addr)}` : ''
  if (v.state === 'starting') return 'Starting the recorder…'
  if (v.state === 'stopping') return 'Stopping…'
  const calls = `${n.calls} call${n.calls === 1 ? '' : 's'}`
  const reqs = `${n.requests} request${n.requests === 1 ? '' : 's'}`
  return `${v.paused ? 'Paused' : 'Recording'}${where} · ${calls} · ${reqs}${n.ignored ? ` · ${n.ignored} ignored` : ''}`
}

/** What the ignored heading says. */
export function ignoredHeading(n: number): string {
  return n === 0 ? 'Nothing ignored' : `Ignored (${n})`
}

/** The ignored groups the person could add back, with the call numbers of each. */
export const addable = (groups: RecIgnored[]): number[] => groups.filter((g) => g.canAdd).flatMap((g) => g.calls)

/** The call numbers of the groups with one reason (the "Add all like this" button). */
export const sameReason = (groups: RecIgnored[], reason: string): number[] => groups.filter((g) => g.canAdd && g.reason === reason).flatMap((g) => g.calls)

/** One word for what happened to a call, for the list. */
export function stateWord(state: string): string {
  switch (state) {
    case 'kept': return 'kept'
    case 'ignored': return 'ignored'
    case 'unsupported': return 'not recorded'
    case 'failed': return 'failed'
    default: return state
  }
}

/** Keys with one toggled. */
export function toggled(keys: string[], key: string): string[] {
  return keys.includes(key) ? keys.filter((k) => k !== key) : [...keys, key]
}

/** The review's requests to keep: ticked ones, in the order the list has them. Failed ones start unticked. */
export function startTicked(rs: RecRequest[]): string[] {
  return rs.filter((r) => r.statuses.length === 0 || r.statuses.some((s) => s < 400)).map((r) => r.key)
}

/** The button that keeps them. */
export function keepLabel(n: number): string {
  return n === 0 ? 'Keep nothing' : `Keep ${n} request${n === 1 ? '' : 's'}`
}

/** What the setup says after a keep: what was written, and where the credentials went or why they did not. */
export function keptLine(k: { requests: number; examples: number; flows: number; environment?: string; secrets?: string[]; secretsError?: string; replaced?: number; versions?: number; scenarios?: string[] }): string {
  const parts = k.requests || !(k.replaced || k.versions || k.scenarios?.length) ? [`${k.requests} request${k.requests === 1 ? '' : 's'}`] : []
  if (k.examples) parts.push(`${k.examples} example${k.examples === 1 ? '' : 's'}`)
  if (k.flows) parts.push(`${k.flows} flow${k.flows === 1 ? '' : 's'}`)
  if (k.replaced) parts.push(`${k.replaced} replaced`)
  if (k.versions) parts.push(`${k.versions} version${k.versions === 1 ? '' : 's'} added`)
  if (k.scenarios?.length) parts.push(`${k.scenarios.length} scenario${k.scenarios.length === 1 ? '' : 's'} (${k.scenarios.join(', ')})`)
  let line = `Kept ${parts.join(', ')}.`
  const saved = k.secrets ?? []
  if (saved.length) line += ` ${saved.length} secret${saved.length === 1 ? '' : 's'} (${saved.join(', ')}) stored in ${k.environment}.`
  if (k.secretsError) line += ` Some credentials were not stored: ${k.secretsError}`
  return line
}

/** What the review says about the credentials the calls carried, or nothing when they carried none. */
export function credentialsLine(names: string[], environments: string[]): string {
  if (names.length === 0) return ''
  const list = names.join(', ')
  return environments.length
    ? `These calls carried credentials (${list}). The requests read them as secrets; choose the environment to store them in.`
    : `These calls carried credentials (${list}). The requests read them as secrets, and there is no environment to store them in yet: add one, then set them there.`
}

/** The environment the credentials are offered to be stored in: the one in use, else the first. */
export function defaultEnvironment(environments: string[], selected: string): string {
  return environments.includes(selected) ? selected : (environments[0] ?? '')
}

/** The APIs to offer under the address box: those the typed text is part of (all, when nothing is typed), at most `limit`
 *  unless `all`, and how many more there are. The box itself takes any address, so an exact match offers nothing new. */
export function suggest<T extends { url: string }>(list: T[], typed: string, all: boolean, limit = 4): { rows: T[]; more: number } {
  const t = typed.trim().toLowerCase()
  const hits = t ? list.filter((u) => u.url.toLowerCase().includes(t) && u.url.toLowerCase() !== t) : list
  return all ? { rows: hits, more: 0 } : { rows: hits.slice(0, limit), more: Math.max(0, hits.length - limit) }
}

/** "14 requests" for the API a row offers. */
export function usedBy(n: number): string {
  return `${n} request${n === 1 ? '' : 's'}`
}

/** What can be done with a request that is another look at an endpoint, in the order the select offers them. */
export const duplicateActions: { value: string; label: string }[] = [
  { value: 'leave', label: 'Leave out' },
  { value: 'separate', label: 'Save as a request of its own' },
  { value: 'example', label: 'Keep its answers as examples' },
  { value: 'version', label: 'Add as a version' },
  { value: 'scenario', label: 'Add as a scenario' },
  { value: 'overwrite', label: 'Replace what the base sends' },
]

/** A request that is not the base of its set: something is chosen to be done with it. */
export const isMember = (r: Pick<RecRequest, 'set' | 'base'>) => !!r.set && !r.base

/** One line of the review's table: a request, or the saved request that is the base of the ones below it. */
export type RequestRow = { kind: 'saved'; set: string; saved: { path: string; name: string } } | { kind: 'request'; r: RecRequest; depth: 0 | 1 }

/** The requests as the table shows them: a request that is alone is a row; the requests of one endpoint are a base and,
 *  under it, the others. When the collection has the base it is a row of its own above them. */
export function requestRows(requests: RecRequest[]): RequestRow[] {
  const out: RequestRow[] = []
  const done = new Set<string>()
  for (const r of requests) {
    if (!r.set) {
      out.push({ kind: 'request', r, depth: 0 })
      continue
    }
    if (done.has(r.set)) continue
    done.add(r.set)
    const group = requests.filter((x) => x.set === r.set)
    const base = group.find((x) => x.base)
    if (r.saved) out.push({ kind: 'saved', set: r.set, saved: r.saved })
    else if (base) out.push({ kind: 'request', r: base, depth: 0 })
    for (const m of group) if (m !== base) out.push({ kind: 'request', r: m, depth: r.saved ? 0 : 1 })
  }
  return out
}

/** How many of the ticked requests are kept: one that is another look at an endpoint and left out is not. */
export function keptCount(requests: RecRequest[], ticked: string[]): number {
  return requests.filter((r) => ticked.includes(r.key) && !(isMember(r) && r.action === 'leave')).length
}

/** Whether keeping changes a request that exists, which is worth showing first. */
export function changesExisting(requests: RecRequest[], ticked: string[]): boolean {
  return requests.some((r) => ticked.includes(r.key) && isMember(r) && ['overwrite', 'version', 'scenario'].includes(r.action))
}

/** What the warning beside a request says. */
export function duplicateNote(r: RecRequest, baseName = ''): string {
  if (!r.set) return ''
  if (r.saved) return `The collection already has “${r.saved.name}” (${r.saved.path}). Choose what happens to this one.`
  if (r.base) return 'Other requests are another look at this endpoint. This is the one they are measured against.'
  return r.variation > 0 ? `Another look at ${baseName || 'this endpoint'}: it sent something different.` : `Another request for the same endpoint as ${baseName || 'the base'}.`
}
