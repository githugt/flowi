// What the bottom bar says about the open request: its version and the overlays laid over it, as the picker does.
import { pickerLabel } from '$lib/collection/versionpicker'

/**
 * "Variant 2 + vip + slow". `overlay` is the stack as saved: "vip+slow"; `versions` how many the request keeps.
 * "" when there is nothing to tell apart: no version, or only one with no overlay over it.
 */
export function footerLabel(version: string, overlay: string, versions: number): string {
  // Before: every request said "Variant 1", which told nobody anything.
  if (!version || (versions < 2 && !overlay)) return ''
  // Before: "Ver. 2" sat next to the app's "v1.4", and nothing said which was which.
  return 'Variant ' + pickerLabel(version, overlay ? overlay.split('+') : [])
}
