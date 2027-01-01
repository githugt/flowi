// What the notebook screens do with what Go sends that is not drawing: the tab a notebook opens in, the draft a block's
// form holds until it is saved, and the rows of values a block needs. What a block needs, what an earlier block leaves
// that would fit, and what a request reads are all Go's to say (NotebooksService.Needs); this only arranges them.
import type { NotebookBlock, NotebookBlockForm, NotebookNeed, NotebookResult } from '$lib/app/types'

const PREFIX = 'notebook:'

/** The tab node of a notebook: notebook:<collection>/<name>. A collection's id has no "/", so the first one splits them
 *  (a name may: a notebook in a folder is "guides/start"). */
export const notebookNode = (scope: string, name: string): string => `${PREFIX}${scope}/${name}`

/** The collection and name a tab node stands for; null for a node that is not a notebook. */
export function notebookOf(node: string): { scope: string; name: string } | null {
  if (!node.startsWith(PREFIX)) return null
  const rest = node.slice(PREFIX.length)
  const at = rest.indexOf('/')
  return at > 0 && at < rest.length - 1 ? { scope: rest.slice(0, at), name: rest.slice(at + 1) } : null
}

/** What the form of one block holds until Save. */
export interface BlockDraft {
  /** The number the block sets, as typed; empty follows the block above. */
  number: string
  name: string
  env: string
  version: string
  values: Record<string, string>
  expect: string
  assert: string[]
}

export const draftOf = (b: NotebookBlock): BlockDraft => ({ number: b.startsAt ? String(b.startsAt) : '', name: b.name, env: b.env, version: b.version, values: Object.fromEntries(Object.entries(b.values).map(([k, v]) => [k, v ?? ''])), expect: b.expect, assert: [...b.assert] })

/** The form Go writes the block from: the draft, with the block's own target. Empty values and blank checks are left out by Go. */
export const formOf = (b: Pick<NotebookBlock, 'kind' | 'target'>, d: BlockDraft): NotebookBlockForm => ({
  number: d.number, name: d.name, kind: b.kind, target: b.target, env: d.env, version: d.version, values: d.values, expect: d.expect, assert: d.assert,
})

const clean = (d: BlockDraft) => ({
  number: d.number.trim(), name: d.name.trim(), env: d.env, version: d.version.trim(), expect: d.expect.trim(),
  assert: d.assert.map((a) => a.trim()).filter(Boolean),
  values: Object.entries(d.values).filter(([k, v]) => k.trim() && v !== '').sort(([a], [b]) => a.localeCompare(b)),
})

/** Whether the form differs from what is saved. Blank checks and empty values are not a difference: Go leaves them out. */
export const draftChanged = (b: NotebookBlock, d: BlockDraft): boolean => JSON.stringify(clean(draftOf(b))) !== JSON.stringify(clean(d))

/** One row of the "Needs" form. */
export interface NeedRow {
  name: string
  where: string
  default: string
  suggest: string[]
  /** The block gives a value the request does not read by that name: kept, so nothing written is hidden. */
  extra: boolean
}

/**
 * The rows of a block's form: a row for each value the request or flow takes that the block must give, then one for each
 * value the block gives that nothing reads (so it can be seen and removed). A name an environment already holds has no
 * row unless the block gives it a value; those are `fromEnv`, for the Options to say.
 */
export function needRows(needs: NotebookNeed[], values: Record<string, string>): { rows: NeedRow[]; fromEnv: string[] } {
  const rows: NeedRow[] = []
  const fromEnv: string[] = []
  for (const n of needs) {
    if (n.fromEnv && !(n.name in values)) fromEnv.push(n.name)
    else rows.push({ name: n.name, where: n.where, default: n.default, suggest: n.suggest, extra: false })
  }
  for (const name of Object.keys(values)) if (!needs.some((n) => n.name === name)) rows.push({ name, where: '', default: '', suggest: [], extra: true })
  return { rows, fromEnv }
}

/** "{{blocks.login.token}}" as "login › token" for a chip; anything else is as it is. */
export function suggestionLabel(v: string): { block: string; value: string } | null {
  const m = /^\{\{blocks\.([^.}]+)\.(.+)\}\}$/.exec(v.trim())
  return m ? { block: m[1], value: m[2] } : null
}

/** What a block checks, in a few words for the closed Checks section: "expects 201 · 2 checks", or "none". */
export function checksText(d: Pick<BlockDraft, 'expect' | 'assert'>): string {
  const n = d.assert.map((a) => a.trim()).filter(Boolean).length
  const parts = [d.expect.trim() ? `expects ${d.expect.trim()}` : '', n ? `${n} ${n === 1 ? 'check' : 'checks'}` : ''].filter(Boolean)
  return parts.length ? parts.join(' · ') : 'none'
}

/** What the Options hold that is not the default, for the closed section: "named create · staging · version 2", or "defaults". */
export function optionsText(d: Pick<BlockDraft, 'number' | 'name' | 'env' | 'version'>): string {
  const parts = [d.number.trim() ? `number ${d.number.trim()}` : '', d.name.trim() ? `named ${d.name.trim()}` : '', d.env, d.version.trim() ? `version ${d.version.trim()}` : ''].filter(Boolean)
  return parts.length ? parts.join(' · ') : 'defaults'
}

/** The colour word of a result's status, for a chip: passed, failed, or the quiet one. */
export const resultTone = (status: string): 'ok' | 'bad' | 'quiet' => (status === 'passed' ? 'ok' : status === 'failed' || status === 'error' ? 'bad' : 'quiet')

/** The mark before a check or step: ✓ passed, ✗ failed or error, – skipped. */
export const verdictMark = (status: string): string => (status === 'passed' ? '✓' : status === 'failed' || status === 'error' ? '✗' : '–')

/** "2 passed · 1 failed" for the foot of the page; "Not run yet" with no results. */
export function runSummary(results: Record<number, NotebookResult>): string {
  const all = Object.values(results)
  if (!all.length) return 'Not run yet'
  const passed = all.filter((r) => r.status === 'passed').length
  const failed = all.length - passed
  return [passed ? `${passed} passed` : '', failed ? `${failed} failed` : ''].filter(Boolean).join(' · ')
}

/**
 * A notebook name as the library takes it: parts separated by "/", the last the page and the others its folders, each of
 * letters, digits, dot, dash, underscore and space, starting with a letter or digit, no "..", not ending in a dot or a space.
 */
export const validNotebookName = (s: string): boolean => s.split('/').every((p) => /^[A-Za-z0-9][A-Za-z0-9._ -]*$/.test(p) && !p.includes('..') && !/[. ]$/.test(p))

/** A notebook name split into its folders and its page: "guides/start" is folders ["guides"] and page "start". */
export function splitNotebookName(name: string): { folders: string[]; page: string } {
  const parts = name.split('/')
  return { folders: parts.slice(0, -1), page: parts[parts.length - 1] }
}

/** The name a notebook has once it is in `folder` ("" for the top of the collection): the folder, then its own last part. */
export function movedName(name: string, folder: string): string {
  const { page } = splitNotebookName(name)
  return folder ? `${folder}/${page}` : page
}

/** Whether moving a notebook into `folder` would change nothing, because it is already there. */
export function alreadyIn(name: string, folder: string): boolean {
  return movedName(name, folder) === name
}

/** One row of the sidebar's notebook tree: a folder (with its rows) or a notebook. */
export interface NotebookRow {
  /** The folder's path or the notebook's name: unique among the rows of a collection. */
  id: string
  label: string
  folder: boolean
  blocks: number
  problems: number
  children: NotebookRow[]
}

/**
 * The notebooks of a collection as the folders they sit in, folders first and each level in name order, as the tree shows
 * flows. With `query`, only the notebooks whose name has it, and the folders that lead to them.
 */
export function notebookTree(list: { name: string; blocks: number; problems: number }[], query = ''): NotebookRow[] {
  const q = query.trim().toLowerCase()
  const root: NotebookRow = { id: '', label: '', folder: true, blocks: 0, problems: 0, children: [] }
  for (const n of list.filter((x) => !q || x.name.toLowerCase().includes(q))) {
    const { folders, page } = splitNotebookName(n.name)
    let at = root
    let path = ''
    for (const f of folders) {
      path = path ? `${path}/${f}` : f
      let next = at.children.find((c) => c.folder && c.id === path)
      if (!next) {
        next = { id: path, label: f, folder: true, blocks: 0, problems: 0, children: [] }
        at.children.push(next)
      }
      at = next
    }
    at.children.push({ id: n.name, label: page, folder: false, blocks: n.blocks, problems: n.problems, children: [] })
  }
  const order = (rows: NotebookRow[]) => {
    rows.sort((a, b) => Number(b.folder) - Number(a.folder) || a.label.localeCompare(b.label))
    for (const r of rows) order(r.children)
  }
  order(root.children)
  return root.children
}

/** A file name from a title, for the New dialog's suggestion: "Place your first order" is "place-your-first-order". */
export function nameFromTitle(title: string): string {
  const slug = title.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '')
  return slug.slice(0, 60).replace(/-+$/g, '')
}

/**
 * The blocks a Run of block `index` has to run: the block, and the named blocks above it whose values it uses
 * ({{blocks.login.token}}), and theirs in turn. A run starts with nothing from earlier runs, so a block that uses what
 * another left is run together with it, in page order.
 * Before: n/a. Running a block alone that used a value of one above it only said that block had not run.
 */
export function runSet(blocks: Pick<NotebookBlock, 'index' | 'name'>[], values: (index: number) => Record<string, string>, index: number): number[] {
  const wanted = new Set<number>([index])
  const queue = [index]
  while (queue.length) {
    const at = queue.pop()!
    for (const v of Object.values(values(at))) {
      for (const m of v.matchAll(/\{\{\s*blocks\.([^.}\s]+)/g)) {
        const dep = blocks.find((b) => b.name === m[1] && b.index < at)
        if (dep && !wanted.has(dep.index)) {
          wanted.add(dep.index)
          queue.push(dep.index)
        }
      }
    }
  }
  return [...wanted].sort((a, b) => a - b)
}

/**
 * Whether a block's name is worth saying beside its title: not when it is only the title again ("login" on Login, or on
 * auth/login), which would say the same thing twice. The name is still in the settings and where the values are listed.
 */
export function namesApart(name: string, label: string, target: string): boolean {
  const plain = (t: string) => t.toLowerCase().replace(/[^a-z0-9]/g, '')
  const n = plain(name)
  return !!n && n !== plain(label) && n !== plain(target.split('/').pop() ?? '') && n !== plain(target)
}

/** What a response body is, in a few words: its kind and its size ("json · 312 B"), for the line that folds it. */
export function bodyLabel(lang: string, body: string): string {
  const bytes = new TextEncoder().encode(body).length
  const size = bytes < 1024 ? `${bytes} B` : bytes < 1024 * 1024 ? `${(bytes / 1024).toFixed(1)} KB` : `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${lang && lang !== 'text' ? lang : 'text'} · ${size}`
}
