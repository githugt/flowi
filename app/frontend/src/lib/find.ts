// "Find anything" (Cmd/Ctrl+K): the ranking and grouping of what the workspace index lists (Go: vm/search.go). The
// index holds names only, and is rebuilt each time the box opens; this file decides what a word finds and in what order.
// Words are the palette's own (lib/devstatus parseQuery): plain words, and `tag:`, `status:`, `type:`, `in:` and
// `has:problems` narrow the list as they do in the sidebar.
// Before: Cmd+K narrowed the tree by a row's name, method, status and tags, so a URL, a step, a variable, an
// authentication or a schedule could not be found, and the palette's matches were two tiers (starts with, contains).
// Three more terms narrow it: `uses:name` finds the requests and flows that read a variable, a secret or an authentication
// of that name; `response:404` (or `4xx`, `ok`, `failed`) finds saved responses by status; `last:failed` (or `passed`) and
// `last:24h` find the newest run of each flow and newest response of each request, by how it ended or how recent it is.
// Saved responses and runs come from Go as the box is typed in (WorkspaceService.SearchHistory), not from the index.
import { agoText } from './ago'
import { fold } from './fold'
import { hasLabelTerms, labelsMatch, parseQuery, type FilterContext } from './devstatus'
import type { TreeNode } from './types'

/** `goto` is a screen or panel of the window (lib/goto), not something the workspace holds. */
export type FindKind = 'goto' | 'request' | 'flow' | 'environment' | 'variable' | 'auth' | 'schedule' | 'response' | 'run'

export interface FindField {
  label: string
  text: string
}

/** One thing that can be found, as the index lists it. */
export interface FindEntry {
  id: string
  kind: FindKind
  title: string
  method?: string
  type?: string
  status?: string
  tags?: string[]
  where?: string
  detail?: string
  fields?: FindField[]
  /** A request's body, credentials left out: a word finds it, and the row shows a stretch around the match. */
  body?: string
  /** The names a request or flow reads, for `uses:`. */
  uses?: string[]
  /** What is known of a saved response or a run (kind response or run). */
  past?: PastInfo
  /** The tree row that opens it. */
  node?: string
  /** Or the screen, for what has no row. */
  screen?: string
  screenLabel?: string
  /** Or a window action (the menu's names: `activity`, `shortcuts`), run through app.onMenu. */
  action?: string
  /** An icon of its own (lib/icons); the kind's when absent. */
  icon?: string
}

/** What a saved response or run carries beyond an entry. */
export interface PastInfo {
  /** "404", "passed", "failed", "unfinished". */
  status: string
  bad: boolean
  /** When it was made, local time. */
  at: string
  /** The run to open in the run inspector; "" for a response. */
  run: string
}

/** A saved response or run, as Go lists it. */
export interface HistoryHit {
  id: string
  kind: 'response' | 'run'
  title: string
  detail: string
  status: string
  bad: boolean
  at: string
  snippet: string
  snippetLabel: string
  node: string
  run: string
}

/** A stretch of a text, [from, to) in its characters. */
export type Range = [number, number]

export interface FindWhy {
  label: string
  text: string
  ranges: Range[]
}

export interface FindHit {
  entry: FindEntry
  score: number
  /** Where the words fall in the title, for showing them. */
  title: Range[]
  /** The field a word matched that the row does not show already (a URL, a step, a tag). */
  why?: FindWhy
}

export interface FindGroup {
  kind: FindKind | 'recent'
  title: string
  hits: FindHit[]
  /** Hits beyond the cap, left out of `hits`. */
  more: number
}

/** How well a word matches a text, best first. */
export const TIER = { exact: 5, prefix: 4, wordStart: 3, substring: 2, fuzzy: 1 } as const

const GROUPS: { kind: FindKind; title: string }[] = [
  // Few and exact, so they lead: "trash" finds the Trash screen before any request with the word in it.
  { kind: 'goto', title: 'Go to' },
  { kind: 'request', title: 'Requests' },
  { kind: 'flow', title: 'Flows' },
  { kind: 'environment', title: 'Environments' },
  { kind: 'variable', title: 'Variables' },
  { kind: 'auth', title: 'Authentications' },
  { kind: 'schedule', title: 'Schedules' },
]

const PAST_GROUPS: { kind: 'response' | 'run'; title: string }[] = [
  { kind: 'response', title: 'Saved responses' },
  { kind: 'run', title: 'Run history' },
]

/** The hits of a kind shown before "N more"; typing more narrows the rest. */
export const PER_GROUP = 6

const isWordChar = (c: string) => /[\p{L}\p{N}]/u.test(c)

interface Found {
  tier: number
  ranges: Range[]
}

/**
 * How `word` (folded) matches `text`: the text is the word, starts with it, has it at the start of a word (after a
 * space, a slash or a dot, or at a camelCase hump), has it inside, or, when fuzzy is allowed, holds its letters in order
 * close together ("lgn" in "Login"). Nothing when it does not.
 */
export function matchWord(text: string, word: string, fuzzy = false): Found | undefined {
  if (!word) return undefined
  const folded = fold(text)
  // Stretches are reported for the text as written, which is only safe when folding kept every character.
  const same = folded.length === text.length
  const at = (from: number, len: number): Range[] => (same ? [[from, from + len]] : [])
  if (folded === word) return { tier: TIER.exact, ranges: at(0, word.length) }
  if (folded.startsWith(word)) return { tier: TIER.prefix, ranges: at(0, word.length) }
  let first = -1
  let start = -1
  for (let i = folded.indexOf(word); i >= 0; i = folded.indexOf(word, i + 1)) {
    if (first < 0) first = i
    const humpOfCamel = same && i > 0 && /\p{Ll}|\p{N}/u.test(text[i - 1]) && /\p{Lu}/u.test(text[i])
    if (i > 0 && (!isWordChar(folded[i - 1]) || humpOfCamel)) {
      start = i
      break
    }
  }
  if (start >= 0) return { tier: TIER.wordStart, ranges: at(start, word.length) }
  if (first >= 0) return { tier: TIER.substring, ranges: at(first, word.length) }
  return fuzzy ? subsequence(folded, word, same) : undefined
}

// A subsequence counts only for a word of three letters or more whose letters sit within a short stretch of the text,
// so "lgn" finds "Login" and a long URL does not match every short word.
function subsequence(folded: string, word: string, same: boolean): Found | undefined {
  if (word.length < 3) return undefined
  const at: number[] = []
  let from = 0
  for (const ch of word) {
    const i = folded.indexOf(ch, from)
    if (i < 0) return undefined
    at.push(i)
    from = i + 1
  }
  if (at[at.length - 1] - at[0] + 1 > word.length + 2) return undefined
  return { tier: TIER.fuzzy, ranges: same ? at.map((i): Range => [i, i + 1]) : [] }
}

/** The ranges of a text merged where they touch or overlap, in order. */
export function mergeRanges(ranges: Range[]): Range[] {
  const out: Range[] = []
  for (const [from, to] of [...ranges].sort((a, b) => a[0] - b[0])) {
    const last = out[out.length - 1]
    if (last && from <= last[1]) last[1] = Math.max(last[1], to)
    else out.push([from, to])
  }
  return out
}

/** A text cut into the stretches the ranges cover and the stretches between, for showing the hits. */
export function cutRanges(text: string, ranges: Range[]): { text: string; hit: boolean }[] {
  const parts: { text: string; hit: boolean }[] = []
  let at = 0
  for (const [from, to] of mergeRanges(ranges)) {
    if (from > at) parts.push({ text: text.slice(at, from), hit: false })
    parts.push({ text: text.slice(from, to), hit: true })
    at = to
  }
  if (at < text.length || !parts.length) parts.push({ text: text.slice(at), hit: false })
  return parts
}

/** What a word can match in an entry, best field first: the title, then what the row shows, then the index's fields. */
interface Place {
  label: string
  text: string
  /** Shown in the row already, so a match there needs no "why" line. */
  shown: boolean
  title: boolean
  /** A long text (a body): a match there ranks below a match in a short field, and the row shows a stretch around it. */
  long?: boolean
}

function placesOf(e: FindEntry): Place[] {
  const own = (label: string, text: string | undefined, shown: boolean): Place[] => (text ? [{ label, text, shown, title: false }] : [])
  return [
    { label: 'Name', text: e.title, shown: true, title: true },
    ...own('Method', e.method, true),
    ...own('Where', e.where, true),
    ...own('Detail', e.detail, true),
    ...own('Status', e.status, false),
    ...(e.tags ?? []).flatMap((t) => own('Tag', t, false)),
    ...(e.fields ?? []).map((f) => ({ label: f.label, text: f.text, shown: false, title: false })),
    ...(e.body ? [{ label: 'Body', text: e.body, shown: false, title: false, long: true }] : []),
  ]
}

/** How far a match in a long text ranks below the same match in a short field. */
const LONG_PENALTY = 3

const SNIPPET_SIDE = 36

/** The stretch of a long text around its first range, on one line, with the ranges moved to match; an ellipsis where it is cut. */
export function snippetAround(text: string, ranges: Range[], side = SNIPPET_SIDE): { text: string; ranges: Range[] } {
  const [from, to] = ranges[0] ?? [0, 0]
  const start = Math.max(0, from - side)
  const end = Math.min(text.length, to + side)
  const cut = text.slice(start, end)
  const lead = start > 0 ? '…' : ''
  // Runs of white space become one space, which moves the characters after them: the ranges are worked out again by walking.
  let out = lead
  let last = ''
  const map: number[] = []
  for (const ch of cut) {
    const c = /\s/.test(ch) ? ' ' : ch
    if (c === ' ' && last === ' ') {
      map.push(out.length - 1)
      continue
    }
    map.push(out.length)
    out += c
    last = c
  }
  map.push(out.length)
  const moved: Range[] = ranges.flatMap(([a, b]): Range[] => {
    if (a < start || b > end) return []
    return [[map[a - start] ?? 0, map[b - start] ?? out.length]]
  })
  return { text: out + (end < text.length ? '…' : ''), ranges: moved }
}

/** A match in the title outranks any other of the same tier; a better tier outranks the title. */
const scoreOf = (tier: number, title: boolean, long = false) => tier * 10 + (title ? 5 : 0) - (long ? LONG_PENALTY : 0)

function hitOf(e: FindEntry, words: string[]): FindHit | undefined {
  const places = placesOf(e)
  let score = 0
  const title: Range[] = []
  let why: FindWhy | undefined
  for (const word of words) {
    let best: { tier: number; place: Place; ranges: Range[] } | undefined
    for (const p of places) {
      // Letters in order are accepted in the name only: in a URL they would match nearly anything.
      const m = matchWord(p.text, word, p.title)
      if (m && (!best || scoreOf(m.tier, p.title, p.long) > scoreOf(best.tier, best.place.title, best.place.long))) best = { tier: m.tier, place: p, ranges: m.ranges }
    }
    if (!best) return undefined
    score += scoreOf(best.tier, best.place.title, best.place.long)
    if (best.place.title) title.push(...best.ranges)
    else if (!best.place.shown && !why) {
      const shown = best.place.long ? snippetAround(best.place.text, best.ranges) : { text: best.place.text, ranges: best.ranges }
      why = { label: best.place.label, text: shown.text, ranges: shown.ranges }
    }
  }
  return { entry: e, score, title: mergeRanges(title), why }
}

const asLabelled = (e: FindEntry) => ({ id: e.node, tags: e.tags, type: e.type, where: e.where, status: e.status ? { name: e.status, color: '', icon: '' } : undefined })

export interface FindOptions extends FilterContext {
  /** Hits shown for each kind before "more"; PER_GROUP when not given. */
  perGroup?: number
}

export interface FindTokens {
  /** The query without the three terms: what parseQuery reads. */
  rest: string
  uses: string[]
  response: string[]
  last: string[]
}

/**
 * Takes `uses:`, `response:` and `last:` out of a query. A term with nothing after it is dropped, so it does not empty the
 * list while it is being typed.
 */
export function parseFindTokens(query: string): FindTokens {
  const out: FindTokens = { rest: '', uses: [], response: [], last: [] }
  const rest: string[] = []
  for (const raw of query.split(/\s+/).filter(Boolean)) {
    const lower = raw.toLowerCase()
    const term = (['uses', 'response', 'last'] as const).find((t) => lower.startsWith(t + ':'))
    if (!term) rest.push(raw)
    else if (raw.length > term.length + 1) out[term].push(raw.slice(term.length + 1))
  }
  out.rest = rest.join(' ')
  return out
}

/** What to ask Go of the past (saved responses and runs), or null when the query has nothing to ask it. */
export function historyQuery(query: string): { words: string[]; response: string[]; last: string[] } | null {
  const t = parseFindTokens(query)
  if (t.uses.length) return null // `uses:` asks which requests and flows read a name: that is the index's question
  const q = parseQuery(t.rest)
  if (hasLabelTerms(q)) return null // tag:, status:, type:, in: and has: narrow the workspace's own entries
  // Words alone ask only once they are long enough to mean something: each keystroke would read files.
  const asks = t.response.length > 0 || t.last.length > 0 || q.words.some((w) => w.length >= 3)
  return asks ? { words: q.words, response: t.response, last: t.last } : null
}

const usesFold = (names: string[] | undefined) => (names ?? []).map(fold)

/**
 * The entries a query finds, in groups by kind (requests first), best first within a group; entries of equal score keep
 * the order the index gave them, so the list does not shuffle as it is typed. An empty query finds nothing: see
 * recentFinds.
 */
export function findAnything(entries: FindEntry[], query: string, opts: FindOptions = {}): FindGroup[] {
  const t = parseFindTokens(query)
  // Asking for saved responses or the newest runs is a question for the past: the workspace's own entries are not listed.
  if (t.response.length || t.last.length) return []
  const q = parseQuery(t.rest)
  const uses = t.uses.map(fold)
  if (!q.words.length && !hasLabelTerms(q) && !uses.length) return []
  const cap = opts.perGroup ?? PER_GROUP
  const hits: FindHit[] = []
  for (const e of entries) {
    if (hasLabelTerms(q) && !labelsMatch(asLabelled(e), q, opts)) continue
    // Every `uses:` term must be read by the request or flow, by the start of a name.
    if (uses.length && !uses.every((u) => usesFold(e.uses).some((n) => n.startsWith(u)))) continue
    const hit = q.words.length ? hitOf(e, q.words) : { entry: e, score: 0, title: [] }
    if (hit) hits.push(hit)
  }
  return GROUPS.flatMap(({ kind, title }) => {
    const ofKind = hits.map((h, order) => ({ h, order })).filter(({ h }) => h.entry.kind === kind)
    if (!ofKind.length) return []
    const sorted = ofKind.sort((a, b) => b.h.score - a.h.score || a.h.entry.title.length - b.h.entry.title.length || a.order - b.order).map(({ h }) => h)
    return [{ kind, title, hits: sorted.slice(0, cap), more: Math.max(0, sorted.length - cap) }]
  })
}

/** The saved responses and runs Go found, as groups after the workspace's own. */
export function pastGroups(found: HistoryHit[], cap = PER_GROUP): FindGroup[] {
  return PAST_GROUPS.flatMap(({ kind, title }) => {
    // An id is the row's key in the list: two hits with one id would stop the list from drawing, so the first one stays.
    const seen = new Set<string>()
    const ofKind = found.filter((h) => h.kind === kind && !seen.has(h.id) && !!seen.add(h.id))
    if (!ofKind.length) return []
    const hits = ofKind.slice(0, cap).map((h): FindHit => {
      const entry: FindEntry = { id: h.id, kind, title: h.title, detail: h.detail, node: h.node, past: { status: h.status, bad: h.bad, at: h.at, run: h.run } }
      // Go cut the stretch round the match out already, and the words are not found again here: the stretch is shown as is.
      return { entry, score: 0, title: [], why: h.snippet ? { label: h.snippetLabel, text: h.snippet, ranges: [] } : undefined }
    })
    return [{ kind, title, hits, more: Math.max(0, ofKind.length - cap) }]
  })
}

/** What an empty box offers: the requests, flows and environments open in tabs, newest first. */
export function recentFinds(entries: FindEntry[], openNodes: string[], max = PER_GROUP): FindGroup[] {
  const open = openNodes.flatMap((n) => entries.find((e) => e.node === n && e.kind !== 'variable') ?? []).slice(0, max)
  return open.length ? [{ kind: 'recent', title: 'Open now', hits: open.map((entry) => ({ entry, score: 0, title: [] })), more: 0 }] : []
}

/** The hits of all groups in the order they are listed, which is the order the arrow keys walk. */
export const flatHits = (groups: FindGroup[]): FindHit[] => groups.flatMap((g) => g.hits)

/** The quiet second line of a row: why it matched when that is not in the row, else what it is. */
export function previewOf(hit: FindHit, now: Date = new Date()): string {
  const e = hit.entry
  if (e.past) {
    // A saved response or a run: how it ended and how long ago; what matched follows.
    const line = [e.past.status, agoText(e.past.at, now)].filter(Boolean).join(' · ')
    return hit.why ? `${line} · ${hit.why.label}: ${hit.why.text}` : [line, e.detail].filter(Boolean).join(' · ')
  }
  if (hit.why) return `${hit.why.label}: ${hit.why.text}`
  const url = e.fields?.[0]
  if (e.kind === 'request' && url) return url.text
  if (e.kind === 'flow') return `${e.fields?.filter((f) => f.label === 'Step').length ?? 0} steps`
  if (e.kind === 'schedule') return [e.detail, ...(e.fields ?? []).map((f) => f.text)].filter(Boolean).join(' · ')
  return [e.detail, e.where].filter(Boolean).join(' · ')
}

/** The icon of a kind (lib/icons names). */
export const FIND_ICON: Record<FindKind, string> = { goto: 'home', request: 'send', flow: 'flow', environment: 'variables', variable: 'variables', auth: 'auth', schedule: 'clock', response: 'send', run: 'flow' }

/** The tree rows of the workspace by id, for opening a hit by its node. */
export function nodesById(roots: TreeNode[]): Map<string, TreeNode> {
  const out = new Map<string, TreeNode>()
  const walk = (nodes: TreeNode[]) => {
    for (const n of nodes) {
      out.set(n.id, n)
      if (n.children?.length) walk(n.children)
    }
  }
  walk(roots)
  return out
}
