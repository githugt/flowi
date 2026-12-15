import type { AuthField, DropOption } from '$lib/app/types'

/**
 * The menu for a parameter that takes one of a short list of values (an API key's "in"), or null when it is typed:
 * a parameter with no list, or a value that is not one of them (a template such as {{env.where}}, or a typo the
 * engine will refuse), which stays a text box so it can be read and mended.
 * An empty value is the first option, named for what the engine then does ("header (default)"). Picking a place the
 * engine accepts in another letter case ("Query") shows as that place.
 * Before: the API key's "in" was an empty text box that did not say what it was for or what could go in it.
 */
export function choiceOf(f: AuthField): DropOption[] | null {
  const options = f.options ?? []
  const value = f.value.trim()
  if (!options.length || (value !== '' && !options.some((o) => o === value.toLowerCase()))) return null
  return [{ value: '', label: f.default ? `${f.default} (default)` : 'Not set' }, ...options.map((o) => ({ value: o, label: o }))]
}
