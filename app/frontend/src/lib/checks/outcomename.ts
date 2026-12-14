/**
 * What is wrong with an outcome name, "" when nothing is. The rule is the library's (model.ValidOutcomeName): any text,
 * so "not found" and "v1.2 missing" are fine, except empty, a space at either end, a first "-", a control character and
 * ":" (an after_outcome entry joins a step and an outcome with one).
 * Before: only letters, digits, - and _ were accepted, though nothing reads a name apart.
 */
export function outcomeNameProblem(name: string): string {
  if (name === '') return 'Give it a name'
  if (name !== name.trim()) return 'No space at the start or the end'
  if (name.startsWith('-')) return 'It cannot start with -'
  if (name.includes(':')) return 'It cannot contain a colon'
  if (/\p{Cc}/u.test(name)) return 'It cannot contain a control character'
  return ''
}
