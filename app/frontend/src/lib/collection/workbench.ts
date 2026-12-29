// What the Workbench screen says around a question about responses: the starter statement, the names the tables get, and
// the line under the answer. The answer itself (rows, charts, errors) comes from Go; this only words and picks.
import type { WorkbenchAnswer, WorkbenchChoice, WorkbenchTable } from '$lib/app/types'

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
