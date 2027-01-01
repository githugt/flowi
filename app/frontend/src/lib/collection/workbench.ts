// What the Workbench screen says around a question about responses: the starter statement, the names the tables get, and
// the line under the answer. The answer itself (rows, charts, errors) comes from Go; this only words and picks.
import type { WorkbenchAnswer, WorkbenchChoice, WorkbenchJoin, WorkbenchQuestion, WorkbenchTable } from '$lib/app/types'

/** At most this many responses are asked together: more is a join nobody can read. */
export const MAX_SOURCES = 4

/** A response picked, and the name its table has in the statement. */
export interface Picked {
  choice: string
  name: string
}

/** The statement a mode starts with, so the first Run shows something. SQL reads the first picked table. */
export function starter(mode: string, table: string): string {
  return mode === 'path' ? '$.data[*]' : `SELECT * FROM ${table || 'table_name'} LIMIT 50`
}

/** The name a newly picked response gets: the one Go suggested, or that with a number when another pick has it. */
export function freeName(want: string, taken: string[]): string {
  if (!taken.includes(want)) return want
  for (let n = 2; ; n++) if (!taken.includes(`${want}_${n}`)) return `${want}_${n}`
}

/** A typed table name as SQL can use it, which is what Go makes of it, and not one already taken; '' for none. */
export function tableNameFrom(typed: string, taken: string[]): string {
  const plain = typed.trim().replace(/[^A-Za-z0-9_]/g, '_')
  if (!plain) return ''
  return freeName(/^[0-9]/.test(plain) ? `t_${plain}` : plain, taken)
}

/** Picks a response, or drops it when it is already picked. The picks stay in the order they were made. */
export function toggle(picked: Picked[], choice: WorkbenchChoice): Picked[] {
  if (picked.some((p) => p.choice === choice.id)) return picked.filter((p) => p.choice !== choice.id)
  if (picked.length >= MAX_SOURCES) return picked
  return [...picked, { choice: choice.id, name: freeName(choice.tableName, picked.map((p) => p.name)) }]
}

/** Whether Run can do anything: something is picked, every pick has a name of its own, and there is a statement. */
export function canAsk(picked: Picked[], statement: string): boolean {
  const names = picked.map((p) => p.name.trim())
  return picked.length > 0 && statement.trim() !== '' && names.every((n) => n !== '') && new Set(names).size === names.length
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

/** The line under an answer: how many rows, how long, and that there were more than are shown. */
export function answerLine(a: WorkbenchAnswer): string {
  const parts = [plural(a.rows.length, 'row', 'rows')]
  if (a.truncated) parts.push('more not shown')
  parts.push(`${a.millis} ms`)
  return parts.join(' · ')
}

/** What a table has in it, for the reminder beside the statement: its name, rows, where they were found, and columns. */
export function tableLine(t: WorkbenchTable): string {
  const where = t.note ? ` (${t.note})` : ''
  return `${t.name}: ${plural(t.rows, 'row', 'rows')}${where}, columns ${t.columns.join(', ')}`
}

/** Whether a cell is the word null, so it can be drawn as no value. */
export const isNull = (cell: string): boolean => cell === 'null'

// The guided builder. The choices are kept here and Go writes the SQL from them; a column is named "table.column".

export const emptyQuestion = (): WorkbenchQuestion => ({ joins: [], where: [], groupBy: [], show: [], sortBy: '', descending: false })

/** A column that can be chosen, and what can be done with it. */
export interface ColumnOption {
  value: string
  label: string
  kind: string
}

/** The columns of every table, labelled with the table only when there is more than one. */
export function columnOptions(tables: WorkbenchTable[]): ColumnOption[] {
  return tables.flatMap((t) => t.columns.map((c, i) => ({ value: `${t.name}.${c}`, label: tables.length > 1 ? `${t.name}.${c}` : c, kind: t.kinds[i] ?? 'text' })))
}

/** The tests a column of a kind can be put to, in the words the builder uses. */
export function opsFor(kind: string): { id: string; label: string }[] {
  const same = [{ id: 'is', label: 'is' }, { id: 'is_not', label: 'is not' }]
  const there = [{ id: 'empty', label: 'is empty' }, { id: 'present', label: 'has a value' }]
  if (kind === 'bool') return [...same, ...there]
  if (kind === 'number') return [...same, { id: 'gt', label: 'is more than' }, { id: 'ge', label: 'is at least' }, { id: 'lt', label: 'is less than' }, { id: 'le', label: 'is at most' }, ...there]
  return [{ id: 'contains', label: 'contains' }, ...same, ...there]
}

export const needsValue = (op: string): boolean => op !== 'empty' && op !== 'present'

/** The ways a column of the answer can be written. Totals and averages are offered for numbers only. */
export const SHOWS = [
  { id: '', label: 'column' }, { id: 'count', label: 'count of rows' }, { id: 'sum', label: 'total of' }, { id: 'avg', label: 'average of' }, { id: 'min', label: 'smallest' }, { id: 'max', label: 'largest' },
]

/** The columns a Show of this function can be over. */
export const showColumns = (func: string, columns: ColumnOption[]): ColumnOption[] => (func === 'sum' || func === 'avg' ? columns.filter((c) => c.kind === 'number') : columns)

/** A join for every table after the first: the one already chosen, else the likely one Go found. */
export function syncJoins(joins: WorkbenchJoin[], names: string[], likely: WorkbenchJoin[]): WorkbenchJoin[] {
  return names.slice(1).map((name) => joins.find((j) => j.table === name) ?? likely.find((j) => j.table === name) ?? { table: name, left: '', right: '' })
}

/** The question after a table got another name: every column of it follows. */
export function renameTable(q: WorkbenchQuestion, from: string, to: string): WorkbenchQuestion {
  const ref = (r: string) => (r.startsWith(from + '.') ? to + r.slice(from.length) : r)
  return {
    ...q,
    joins: q.joins.map((j) => ({ ...j, table: j.table === from ? to : j.table, left: ref(j.left) })),
    where: q.where.map((c) => ({ ...c, column: ref(c.column) })),
    groupBy: q.groupBy.map(ref),
    show: q.show.map((s) => ({ ...s, column: ref(s.column) })),
  }
}

/** The picker's scope that is not a collection: the requests that answered last (Go marks them), which it opens on. */
export const RECENT = 'recent'

/** The collections the choices come from, by name, each with how many it has: there may be many to look through. */
export function choiceCollections(choices: WorkbenchChoice[]): { id: string; name: string; count: number }[] {
  const found = new Map<string, { id: string; name: string; count: number }>()
  for (const c of choices) {
    const at = found.get(c.collectionId)
    if (at) at.count++
    else found.set(c.collectionId, { id: c.collectionId, name: c.collection, count: 1 })
  }
  return [...found.values()].sort((a, b) => a.name.localeCompare(b.name))
}

/** The choices to show: the recent ones, one collection's, or all (""), matching every word typed, the lists apart from
 * the answers that are one row, which there is little to ask. Words typed under Recent look through everything, and so
 * does Recent when nothing left to offer is recent. */
export function pickerChoices(choices: WorkbenchChoice[], filter: string, scope: string): { lists: WorkbenchChoice[]; singles: WorkbenchChoice[] } {
  const words = filter.toLowerCase().split(/\s+/).filter(Boolean)
  const recent = scope === RECENT && !words.length && choices.some((c) => c.recent)
  const shown = choices.filter((c) => {
    if (recent) return c.recent
    if (scope && scope !== RECENT && c.collectionId !== scope) return false
    const text = `${c.verb} ${c.request} ${c.path} ${c.collection} ${c.what} ${c.kept}`.toLowerCase()
    return words.every((w) => text.includes(w))
  })
  return { lists: shown.filter((c) => c.rows > 1), singles: shown.filter((c) => c.rows <= 1) }
}

/** A cell that holds a list or an object, said in a few words; null for any other. */
export function nestedCell(value: string): string | null {
  if (!/^[[{]/.test(value)) return null
  try {
    const got: unknown = JSON.parse(value)
    if (Array.isArray(got)) return got.length ? plural(got.length, 'item', 'items') : 'empty list'
    if (got && typeof got === 'object') {
      const n = Object.keys(got).length
      return n ? plural(n, 'field', 'fields') : 'empty'
    }
  } catch {
    // Text that only starts like JSON is shown as it is.
  }
  return null
}

export const rowCount = (n: number): string => plural(n, 'row', 'rows')

/** The question without a table that was taken out: its join and everything that named its columns. */
export function dropTable(q: WorkbenchQuestion, table: string): WorkbenchQuestion {
  const gone = (r: string) => r.startsWith(table + '.')
  return {
    ...q,
    joins: q.joins.filter((j) => j.table !== table && !gone(j.left)),
    where: q.where.filter((c) => !gone(c.column)),
    groupBy: q.groupBy.filter((g) => !gone(g)),
    show: q.show.filter((s) => !gone(s.column)),
    sortBy: '',
  }
}

/** The question with one more condition, on the first column; unchanged when there is no column. */
export function newCondition(q: WorkbenchQuestion, columns: ColumnOption[], column = columns[0]?.value): WorkbenchQuestion {
  const on = columns.find((c) => c.value === column)
  return on ? { ...q, where: [...q.where, { column: on.value, op: opsFor(on.kind)[0]!.id, value: '' }] } : q
}

/** The question grouped by one more column: the one named, else the first that is not a number. */
export function newGroup(q: WorkbenchQuestion, columns: ColumnOption[], column?: string): WorkbenchQuestion {
  const free = columns.filter((c) => !q.groupBy.includes(c.value))
  // Rows are usually grouped by what many of them share (a status, a kind), not by the id that tells each apart.
  const shared = () => free.find((c) => /(status|state|type|kind|category)$/i.test(c.value)) ?? free.find((c) => c.kind !== 'number' && !/(^|\.)id$/i.test(c.value)) ?? free[0]
  const by = column ? free.find((c) => c.value === column) : shared()
  return by ? { ...q, groupBy: [...q.groupBy, by.value] } : q
}

/** The question with one more thing shown. Beside a group a total is the likely thing; on its own, a column. */
export function newShow(q: WorkbenchQuestion, columns: ColumnOption[]): WorkbenchQuestion {
  const number = columns.find((c) => c.kind === 'number' && !/(^|[._])id$/i.test(c.value))
  const next = q.groupBy.length ? (number ? { func: 'sum', column: number.value } : { func: 'count', column: '' }) : { func: '', column: columns[0]?.value ?? '' }
  return { ...q, show: [...q.show, next] }
}

/** The column of the builder an answer's column came from: its own name, or "table_column" for a joined table's. */
export function columnRef(name: string, from: string, columns: ColumnOption[]): ColumnOption | undefined {
  return columns.find((c) => c.value === `${from}.${name}`) ?? columns.find((c) => c.value.replace('.', '_') === name)
}

/** A statement cut into its words of SQL (keyword) and the rest, to mark the words. Joined, it is the statement. */
export function sqlParts(statement: string): { text: string; keyword: boolean }[] {
  return statement
    .split(/(\b(?:SELECT|FROM|LEFT JOIN|ON|WHERE|AND|GROUP BY|ORDER BY|AS|DESC|SUM|COUNT|AVG|MIN|MAX)\b)/g)
    .map((text, i) => ({ text, keyword: i % 2 === 1 }))
    .filter((p) => p.text)
}

/** For each column of some rows: the largest size of its numbers when it holds only numbers, else null. */
export function numberColumns(rows: string[][], count: number): (number | null)[] {
  return Array.from({ length: count }, (_, i) => {
    const cells = rows.map((r) => r[i] ?? '').filter((c) => !isNull(c) && c !== '')
    if (!cells.length || cells.some((c) => !Number.isFinite(Number(c)))) return null
    return Math.max(...cells.map((c) => Math.abs(Number(c))))
  })
}

/** The colour of a cell that says how something stands, for a column so named; '' for any other cell. */
export function standingTone(column: string, value: string): string {
  if (!/(^|_)(status|state)$/i.test(column) || isNull(value) || !value) return ''
  if (/^(paid|ok|success|succeeded|active|done|completed|shipped|passed)$/i.test(value)) return 'var(--c-green)'
  if (/^(open|pending|new|processing|waiting|draft)$/i.test(value)) return 'var(--c-amber)'
  if (/^(failed|error|cancelled|canceled|refunded|rejected|expired)$/i.test(value)) return 'var(--c-pink)'
  return 'var(--c-blue)'
}
