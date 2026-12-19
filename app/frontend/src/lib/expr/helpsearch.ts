// What the search box in the expression help shows: the rows of all three tabs (names, operators and functions,
// $generators) whose name, words or example hold what was typed, so the person need not know which tab a thing is on.

export interface HelpRow {
  name: string
  what: string
  example?: string
}

export interface HelpGroups {
  names: HelpRow[]
  tools: HelpRow[]
  generators: HelpRow[]
}

export type HelpTab = keyof HelpGroups

/** The tabs in the order they are shown, with the words each is called by. */
export const HELP_TABS: { id: HelpTab; label: string }[] = [
  { id: 'names', label: 'Names' },
  { id: 'tools', label: 'Operators and functions' },
  { id: 'generators', label: '$generators' },
]

/** Whether every word of `query` (any case, any order) is in the row's name, words or example. An empty query holds everything. */
export function rowMatches(row: HelpRow, query: string): boolean {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (!words.length) return true
  const hay = `${row.name} ${row.what} ${row.example ?? ''}`.toLowerCase()
  return words.every((w) => hay.includes(w))
}

/** The tabs that have a match, each with its matching rows; a tab with none is left out. */
export function searchHelp(help: HelpGroups, query: string): { id: HelpTab; label: string; rows: HelpRow[] }[] {
  return HELP_TABS.map((t) => ({ ...t, rows: help[t.id].filter((r) => rowMatches(r, query)) })).filter((g) => g.rows.length > 0)
}

/** The worked examples that hold what was typed. */
export function searchExamples(examples: string[], query: string): string[] {
  return examples.filter((e) => rowMatches({ name: e, what: '' }, query))
}
