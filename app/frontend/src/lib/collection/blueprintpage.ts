// What the blueprints page shows: the starting hooks of each type of request (the collection's own version of a
// built-in one where it keeps one), the add-ons and the flow templates, each under its heading.
import type { BlueprintsView } from '$lib/app/types'

export type Blueprint = BlueprintsView['blueprints'][number]
export type Variant = BlueprintsView['variants'][number]
export type PageTab = 'new' | 'add-ons' | 'flows'

/** One phase of a type's starting hooks: what a new request gets, and the built-in it stands in for, if it does. */
export interface Phase {
  phase: 'pre' | 'post'
  hooks: Blueprint
  /** The collection's own version is for every type of this kind, not only the one it is listed under. */
  shared: boolean
}

export interface VariantRow {
  variant: Variant
  phases: Phase[]
  replaced: boolean
}

export interface Section<T> {
  title: string
  rows: T[]
}

/**
 * The hooks a new request of the variant starts with in the collection, phase by phase: the collection's own version
 * for the variant, else its own for the variant's kind, else the built-in one. This is the order Flowi seeds in.
 */
export function phasesOf(blueprints: readonly Blueprint[], variant: Variant, collection: string): Phase[] {
  const out: Phase[] = []
  for (const phase of ['pre', 'post'] as const) {
    const at = blueprints.filter((b) => b.tab === 'new' && b.phase === phase)
    const own = (of: string) => at.find((b) => !b.builtIn && b.collection === collection && b.defaultOf === of)
    const mine = own(variant.id)
    const kind = mine ? undefined : own(variant.kind)
    const hooks = mine ?? kind ?? at.find((b) => b.builtIn && b.defaultOf === variant.id)
    if (hooks) out.push({ phase, hooks, shared: !!kind })
  }
  return out
}

/** The new-requests tab: the types under their headings. */
export function variantSections(view: BlueprintsView, collection: string): Section<VariantRow>[] {
  const rows = view.variants.map((variant) => {
    const phases = phasesOf(view.blueprints, variant, collection)
    return { variant, phases, replaced: phases.some((p) => !p.hooks.builtIn) }
  })
  return grouped(rows, (r) => r.variant.group)
}

/** The add-ons or flow templates, under their headings: the built-in groups first, then what you made. */
export function sectionsOf(view: BlueprintsView, tab: Exclude<PageTab, 'new'>): Section<Blueprint>[] {
  return grouped(
    view.blueprints.filter((b) => b.tab === tab),
    (b) => b.section,
  )
}

function grouped<T>(rows: readonly T[], title: (row: T) => string): Section<T>[] {
  const out: Section<T>[] = []
  for (const row of rows) {
    const found = out.find((s) => s.title === title(row))
    if (found) found.rows.push(row)
    else out.push({ title: title(row), rows: [row] })
  }
  return out
}
