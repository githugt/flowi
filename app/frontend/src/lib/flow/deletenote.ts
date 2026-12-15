// The question before steps are deleted: what goes with them and what will be left reading nothing.
// Before: it said only "Delete the step x?", so a loop with eight steps and a check that read one of them looked small.
import { plural } from '$lib/format/plural'

export interface DeleteImpact {
  steps: number
  readBy: string[]
}

/** The first few names of a long list, then how many more: a question about forty steps must not run off the screen. */
export function namesCapped(names: string[], cap = 8): string {
  if (names.length <= cap) return names.join(', ')
  return `${names.slice(0, cap).join(', ')} and ${names.length - cap} more`
}

/** The sentence that follows "Delete <what>?": the extra steps that go, and the steps that read what is deleted. */
export function impactNote(selected: number, impact: DeleteImpact | null): string {
  if (!impact) return ''
  const parts: string[] = []
  const inside = impact.steps - selected
  if (inside > 0) parts.push(`${plural(inside, 'step')} inside ${inside === 1 ? 'it goes' : 'them go'} too.`)
  if (impact.readBy.length) parts.push(`${namesCapped(impact.readBy)} ${impact.readBy.length === 1 ? 'reads' : 'read'} ${impact.steps === 1 ? 'its' : 'their'} result and will then read nothing.`)
  return parts.join(' ')
}
