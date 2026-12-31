// What the Settings screen says for a value or a description, in the window's words rather than settings.yaml's.
// Before: help texts listed theme ids ("solarized-light") and keys ("appearance.palette_file"), and Language read "en".
import { labelOf } from './settings'

const VALUES: Record<string, string> = { en: 'English', 'built-in': 'Built-in', 'side-by-side': 'Side by side', 'flowi-dark': 'Flowi dark', 'flowi-light': 'Flowi light' }

const DESCRIPTIONS: Record<string, string> = {
  'appearance.theme': "The window's colours. System follows your computer's light or dark mode; Custom reads your palette file.",
}

/** A choice as it is shown: "solarized-light" is "Solarized light". */
export function optionLabel(value: string): string {
  if (VALUES[value]) return VALUES[value]
  const words = value.replace(/-/g, ' ')
  return words.charAt(0).toUpperCase() + words.slice(1)
}

/** A setting's description with the keys of other settings replaced by their names on this screen. */
export function helpText(f: { name: string; description: string }, names: ReadonlySet<string>): string {
  return DESCRIPTIONS[f.name] ?? f.description.replace(/\b[a-z_]+(?:\.[a-z_]+)+\b/g, (key) => (names.has(key) ? `“${labelOf(key)}”` : key))
}

/** Themes that paint the same colours as another (app.css): left off the list unless one of them is the choice. */
const SAME_AS = new Set(['classic', 'flowi-dark', 'flowi-light'])

export const themeChoices = (all: readonly string[], chosen: string): string[] => all.filter((t) => t === chosen || !SAME_AS.has(t))
