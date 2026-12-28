import type { SettingView } from '$lib/app/types'

/** One setting the Appearance preview follows: what it is called, what it is set to now, and which part of the picture it moves. */
export interface Influence {
  name: string
  label: string
  value: string
  where: string
}

// In the order the page lists them. `where` finishes the sentence "<setting> <value> · …".
const FOLLOWED: { name: string; label: string; where: string }[] = [
  { name: 'appearance.theme', label: 'Theme', where: 'every colour' },
  { name: 'appearance.accent', label: 'Accent', where: 'the 42 in the address, and highlights' },
  { name: 'appearance.send_button', label: 'Send button', where: 'the Send button' },
  { name: 'appearance.density', label: 'Density', where: 'the space around rows and buttons' },
  { name: 'appearance.font', label: 'Font', where: 'the text' },
  { name: 'appearance.mono_font', label: 'Code font', where: 'the address and the body' },
  { name: 'appearance.font_size', label: 'Font size', where: 'the size of all text' },
]

/**
 * The settings the preview moves with and their value now, so the page says what changes the picture instead of leaving it to be found.
 * Before: the preview said it "follows the settings below", and named none; a setting that did nothing to it (a layout, a URL colour)
 * looked broken.
 */
export function previewInfluences(all: SettingView[]): Influence[] {
  return FOLLOWED.map((f) => {
    const field = all.find((x) => x.name === f.name)
    const raw = field?.value ?? ''
    return { name: f.name, label: f.label, value: raw === '' ? 'built-in' : raw, where: f.where }
  })
}
