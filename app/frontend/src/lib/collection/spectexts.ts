import type { SpecText } from '$lib/app/types'

/** What the person typed and has not saved yet, by item and field. */
export type Drafts = Record<string, string>

export const draftKey = (item: string, field: string) => `${item}\n${field}`

/** The text shown for a field: the draft when there is one, else what is saved. */
export function shown(texts: SpecText[], drafts: Drafts, item: string, field: string): string {
  const key = draftKey(item, field)
  if (key in drafts) return drafts[key]
  return texts.find((t) => t.item === item)?.fields.find((f) => f.name === field)?.value ?? ''
}

export interface TextChange {
  item: string
  field: string
  value: string
}

/** The drafts that differ from what is saved, in the order of the description. */
export function changesOf(texts: SpecText[], drafts: Drafts): TextChange[] {
  const out: TextChange[] = []
  for (const t of texts) {
    for (const f of t.fields) {
      const key = draftKey(t.item, f.name)
      if (key in drafts && drafts[key] !== f.value) out.push({ item: t.item, field: f.name, value: drafts[key] })
    }
  }
  return out
}

/** Whether an item has an unsaved draft or a saved edit: the list marks it. */
export function itemMark(t: SpecText, drafts: Drafts): '' | 'unsaved' | 'edited' {
  if (changesOf([t], drafts).length) return 'unsaved'
  return t.fields.some((f) => f.edited) ? 'edited' : ''
}

/** What the list of items shows: the operations whose label, id or texts contain the filter. */
export function matching(texts: SpecText[], filter: string): SpecText[] {
  const q = filter.trim().toLowerCase()
  if (!q) return texts
  return texts.filter((t) => [t.label, t.operationId, ...t.fields.map((f) => f.value)].some((s) => s.toLowerCase().includes(q)))
}
